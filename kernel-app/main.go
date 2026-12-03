package main

import (
	"syscall"
	"embed"
	"strings"

	webview2 "github.com/jchv/go-webview2"
)

//go:embed ui/app.html ui/app.js assets/wallpaper.png
var assets embed.FS

// Интерфейс целиком (HTML + встроенный JS) — отдаётся окну напрямую, без локального веб-сервера
func uiPage() string {
	html, _ := assets.ReadFile("ui/app.html")
	js, _ := assets.ReadFile("ui/app.js")
	return strings.Replace(string(html), `<script src="app.js"></script>`, "<script>"+string(js)+"</script>", 1)
}

func main() {
	initLog()

	// Тихий режим для задачи «Авто-очистка» (без окна)
	for _, a := range osArgs() {
		if a == "--autoclean" {
			logLine("INFO", "Авто-очистка по расписанию")
			cleanTemp()
			logLine("OK", "Авто-очистка завершена")
			return
		}
	}

	// Прогреваем «тяжёлые» данные в фоне, пока создаётся окно — вкладки откроются мгновенно
	warmup()

	winW, winH := windowSize()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug: false,
		WindowOptions: webview2.WindowOptions{
			Title:  "KERNEL",
			Width:  winW,
			Height: winH,
			Center: true,
			IconId: 1, // ресурс иконки из winres (.syso)
		},
	})
	if w == nil {
		showFatal("Не удалось запустить окно. Установите «Microsoft Edge WebView2 Runtime».")
		return
	}
	defer w.Destroy()

	w.SetSize(900, 600, webview2.HintMin)

	// ---- привязка Go-функций к интерфейсу ----
	bind := func(name string, f interface{}) {
		if err := w.Bind(name, f); err != nil {
			logLine("ERR", "bind "+name+": "+err.Error())
		}
	}
	bind("sysInfo", apiSysInfo)
	bind("balance", apiBalance)
	bind("checkUpdate", apiCheckUpdate)
	bind("appVersion", apiAppVersion)
	bind("vbsStatus", apiVbsStatus)
	bind("vbsRevert", apiVbsRevert)
	bind("tweaks", apiTweaks)
	bind("applyTweaks", apiApplyTweaks)
	bind("applyAll", apiApplyAll)
	bind("revertTweaks", apiRevertTweaks)
	bind("fpsCheck", apiFpsCheck)
	bind("fpsFix", apiFpsFix)
	bind("startupList", apiStartupList)
	bind("startupSet", apiStartupSet)
	bind("revertAll", apiRevertAll)
	bind("cleanScan", apiCleanScan)
	bind("clean", apiClean)
	bind("uwpList", apiUwpList)
	bind("removeUwp", apiRemoveUwp)
	bind("removeComp", apiRemoveComp)
	bind("appsList", apiAppsList)
	bind("install", apiInstall)
	bind("downloadAll", apiDownloadAll)
	bind("logLines", apiLogLines)
	bind("toggleAutoClean", apiToggleAutoClean)
	bind("autoCleanStatus", apiAutoCleanStatus)
	bind("edgeStatus", apiEdgeStatus)
	bind("openUrl", apiOpenUrl)
	bind("launchApp", apiLaunchApp)
	bind("reboot", apiReboot)
	bind("freshList", apiFreshList)
	bind("freshApply", apiFreshApply)
	bind("procCount", apiProcCount)

	w.SetHtml(uiPage())
	w.Run()
}

func osArgs() []string { return osArgsImpl }


// Размер окна от экрана пользователя: ~85% ширины и высоты, но не меньше минимума и не больше экрана
func windowSize() (uint, uint) {
	user32 := syscall.NewLazyDLL("user32.dll")
	gsm := user32.NewProc("GetSystemMetrics")
	sw, _, _ := gsm.Call(0) // SM_CXSCREEN
	sh, _, _ := gsm.Call(1) // SM_CYSCREEN
	w, h := uint(float64(sw)*0.85), uint(float64(sh)*0.85)
	if w > 1700 {
		w = 1700
	}
	if h > 1000 {
		h = 1000
	}
	if w < 1000 {
		w = uint(sw)
	}
	if h < 640 {
		h = uint(sh)
	}
	return w, h
}
