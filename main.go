package main

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/systray"
)

type containerItem struct {
	item *systray.MenuItem
	stop *systray.MenuItem
	copy *systray.MenuItem
}

var (
	containerPath  string
	isVMRunning    bool
	mu             sync.Mutex
	containerItems []containerItem
	mCheck         *systray.MenuItem
	mStartStop     *systray.MenuItem
	mContainers    *systray.MenuItem
	mQuit          *systray.MenuItem

	prevNamesMu sync.Mutex
	prevNames   []string
)

func main() {
	systray.Run(onReady, onExit)
}

func onReady() {
	containerPath = findContainerPath()

	systray.SetTitle("X")
	systray.SetTooltip("container VM: not active")

	mStartStop = systray.AddMenuItem("Start System", "Start the container machine")
	mStartStop.Disable()
	mCheck = systray.AddMenuItem("Refresh", "Force status refresh")
	systray.AddSeparator()
	mQuit = systray.AddMenuItem("Quit", "Exit application")
	systray.AddSeparator()
	mContainers = systray.AddMenuItem("Containers", "")
	mContainers.Disable()

	// Placeholders for container list (max 5)
	for i := range 5 {
		item := systray.AddMenuItem("", "")
		item.Hide()
		stopItem := item.AddSubMenuItem("Stop", "Stop the container")
		copyItem := item.AddSubMenuItem("Copy", "Copy the container name")
		containerItems = append(containerItems, containerItem{
			item: item,
			stop: stopItem,
			copy: copyItem,
		})

		// Click to stop container
		go func(idx int) {
			for range containerItems[idx].stop.ClickedCh {
				stopContainer(idx)
			}
		}(i)
		// Click to copy container name
		go func(idx int) {
			for range containerItems[idx].copy.ClickedCh {
				copyContainerName(idx)
			}
		}(i)
	}

	// First check immediately
	go checkContainerStatus()

	// Periodic check every 5s
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			checkContainerStatus()
		}
	}()

	// Menu item actions
	go func() {
		for range mCheck.ClickedCh {
			checkContainerStatus()
		}
	}()

	go func() {
		for range mStartStop.ClickedCh {
			startStop()
		}
	}()

	go func() {
		<-mQuit.ClickedCh
		systray.Quit()
	}()
}

func onExit() {}

func findContainerPath() string {
	out, err := exec.Command("which", "container").Output()
	if err != nil {
		return "/opt/homebrew/bin/container" // fallback
	}
	return strings.TrimSpace(string(out))
}

func checkContainerStatus() {
	cmd := exec.Command(containerPath, "system", "status", "--format", "json")
	out, err := cmd.Output()
	var running bool
	if err == nil {
		var info struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(out, &info) == nil {
			running = strings.EqualFold(info.Status, "running")
		}
	}
	updateUI(running)
}

func startStop() {
	mu.Lock()
	running := isVMRunning
	mu.Unlock()

	mStartStop.Disable()
	if running {
		exec.Command(containerPath, "system", "stop").Start()
	} else {
		exec.Command(containerPath, "system", "start").Start()
	}
	time.AfterFunc(2*time.Second, checkContainerStatus)
}

func updateUI(running bool) {
	mu.Lock()
	isVMRunning = running
	mu.Unlock()

	if running {
		//systray.SetTitle("P")
		mStartStop.SetTitle("Stop System")
		mStartStop.SetTooltip("Stop the container system")
		systray.SetTooltip("container system: active")
	} else {
		mStartStop.SetTitle("Start System")
		mStartStop.SetTooltip("Start the container system")
		systray.SetTitle("X")
		systray.SetTooltip("container system: not active")
	}
	if mStartStop.Disabled() {
		mStartStop.Enable()
	}

	updateContainerList(running)
}

func updateContainerList(running bool) {
	if !running {
		for _, item := range containerItems {
			item.item.Hide()
		}
		return
	}

	names := getRunningContainers()
	prevNamesMu.Lock()
	if len(names) > 0 && slices.Equal(names, prevNames) {
		prevNamesMu.Unlock()
		return
	}
	prevNames = names
	prevNamesMu.Unlock()
	systray.SetTitle(strconv.Itoa(len(names)))

	for i, item := range containerItems {
		if i < len(names) {
			item.item.SetTitle(names[i])
			item.item.Enable()
			item.item.Show()
		} else {
			item.item.Hide()
		}
	}
	if len(names) == 0 {
		// Show a single "No container in execution" item; reuse first
		mContainers.SetTitle("No containers")
	} else {
		mContainers.SetTitle("Containers")
	}
}

func copyContainerName(idx int) {
	prevNamesMu.Lock()
	if idx < len(prevNames) {
		name := strings.TrimSpace(prevNames[idx])
		prevNamesMu.Unlock()
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(name)
		cmd.Run()
	} else {
		prevNamesMu.Unlock()
	}
}

func stopContainer(idx int) {
	prevNamesMu.Lock()
	if idx < len(prevNames) {
		name := strings.TrimSpace(prevNames[idx])
		prevNamesMu.Unlock()
		stopContainerName(name)
	} else {
		prevNamesMu.Unlock()
	}
}

func stopContainerName(name string) {
	exec.Command(containerPath, "stop", name).Start()
	time.AfterFunc(2*time.Second, checkContainerStatus)
}

func getRunningContainers() []string {
	out, err := exec.Command(containerPath, "ls", "--format", "json").Output()
	if err != nil {
		return nil
	}
	var infos []struct {
		Configuration struct {
			ID string `json:"id"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(out, &infos); err != nil {
		return nil
	}
	names := make([]string, len(infos))
	for i, v := range infos {
		names[i] = v.Configuration.ID
	}
	return names
}
