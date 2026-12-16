//go:build windows
// +build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// sapiscan enumerates every SAPI voice token and lists the ones that
// contain "Online" or "Natural" (the neural / HD voices) — the same
// filtering the YTGo settings page does.
func main() {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil && !strings.Contains(err.Error(), "0x80010106") {
		fmt.Println("COM 初始化失敗:", err)
		os.Exit(1)
	}
	unknown, err := oleutil.CreateObject("SAPI.SpVoice")
	if err != nil {
		fmt.Println("建立 SAPI.SpVoice 失敗:", err)
		os.Exit(1)
	}
	voice, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		fmt.Println("QueryInterface 失敗:", err)
		os.Exit(1)
	}

	// Wait a few seconds so any lazily-started Online (Natural) engines
	// have time to register before we enumerate.
	time.Sleep(3 * time.Second)

	res, err := oleutil.CallMethod(voice, "GetVoices")
	if err != nil {
		fmt.Println("GetVoices 失敗:", err)
		os.Exit(1)
	}
	voices := res.ToIDispatch()
	if voices == nil {
		fmt.Println("語音清單為 null")
		os.Exit(1)
	}
	countRes, _ := oleutil.GetProperty(voices, "Count")
	count := int(countRes.Val)

	var all []string
	online := 0
	for i := 0; i < count; i++ {
		itemRes, _ := oleutil.CallMethod(voices, "Item", i)
		item := itemRes.ToIDispatch()
		if item == nil {
			continue
		}
		descRes, _ := oleutil.CallMethod(item, "GetDescription")
		desc := descRes.ToString()
		all = append(all, desc)
		item.Release()
		dl := strings.ToLower(desc)
		if strings.Contains(dl, "online") || strings.Contains(dl, "natural") {
			online++
			fmt.Printf("  [ONLINE] %s\n", desc)
		}
	}
	fmt.Printf("\n共 %d 個 token，其中 Online/Natural %d 個\n", count, online)
	if online == 0 {
		fmt.Println("沒看到任何 Online 語音 → 可能原因：")
		fmt.Println("  1. NaturalVoiceSAPIAdapter 的 64-bit 版沒裝（或只裝了 32-bit）")
		fmt.Println("  2. Windows 的 Online (Natural) 語音套件沒下載完成（設定→時間與地區→語言）")
		fmt.Println("  3. SAPI 引擎還在冷啟動，等一下再跑一次")
	}
}
