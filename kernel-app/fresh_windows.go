package main

import (
	"os"
	"strings"
	"os/exec"
	"path/filepath"
)

/* ===== Вкладка «Чистый старт»: базовая настройка свежей Windows ===== */

type FreshItem struct {
	ID, Group, Name, Desc string
	On             bool // рекомендация по умолчанию (не используется для состояния)
	explorer       bool // требуется перезапуск Проводника
	apply          func()
	revert         func()
	applied        func() bool // реальное состояние в системе
}

// GUID значков рабочего стола
const (
	guidRecycle = "{645FF040-5081-101B-9F08-00AA002F954E}"
	guidThisPC  = "{20D04FE0-3AEA-1069-A2D8-08002B30309D}"
	guidUser    = "{59031a47-3f72-44a7-89c5-5595fe6b30ee}"
	guidNetwork = "{F02C1A0D-BE21-4350-88B0-7367FC96EF3C}"
	guidCPanel  = "{5399E694-6CE5-4D6C-8FCE-1D8870FDCBA0}"
	guidSpot    = "{2cc5ca98-6485-489a-920e-b3e88a6ccce3}"
)

func hideDesktopIcon(guid string, hide int) {
	for _, root := range []string{
		`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\NewStartPanel`,
		`HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\ClassicStartMenu`,
	} {
		reg("add", root, "/v", guid, "/t", "REG_DWORD", "/d", itoa(hide), "/f")
	}
}
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	return "1"
}

func freshDefs() []FreshItem {
	adv := advPath
	cdm := `SOFTWARE\Microsoft\Windows\CurrentVersion\ContentDeliveryManager`
	const gStart, gDesk, gView = "Пуск и панель задач", "Рабочий стол", "Вид и Проводник"
	return []FreshItem{
		{ID: "emptystart", Group: gStart, Name: "Пустой Пуск, в нём только Корзина", On: true, explorer: true,
			Desc: "Убирает все закреплённые приложения из Пуска и закрепляет Корзину. Рекомендации и «недавние» тоже скрываются. Срабатывает при следующем входе в систему (Windows 11 24H2 и новее). Потом можно закреплять что угодно, KERNEL это не перезапишет.",
			apply: applyEmptyStart, revert: revertEmptyStart, applied: emptyStartOn},
		{ID: "startclean", Group: gStart, Name: "Без рекламы и рекомендаций в Пуске", On: true, explorer: true,
			Desc: "Убирает рекомендации, «недавно добавленные», советы Microsoft и тихую установку предложенных приложений.",
			apply: func() {
				regDword("HKCU", adv, "Start_IrisRecommendations", 0)
				regDword("HKCU", adv, "Start_TrackDocs", 0)
				regDword("HKCU", adv, "Start_TrackProgs", 0)
				regDword("HKLM", explorerPol, "HideRecommendedSection", 1)
				regDword("HKCU", explorerPol, "HideRecommendedSection", 1)
				for _, v := range []string{"SubscribedContent-338388Enabled", "SubscribedContent-338389Enabled", "SubscribedContent-310093Enabled", "SystemPaneSuggestionsEnabled", "SilentInstalledAppsEnabled", "OemPreInstalledAppsEnabled", "PreInstalledAppsEnabled"} {
					regDword("HKCU", cdm, v, 0)
				}
				regDword("HKLM", `SOFTWARE\Microsoft\PolicyManager\current\device\Start`, "HideRecommendedSection", 1)
			},
			revert: func() {
				regDword("HKCU", adv, "Start_IrisRecommendations", 1)
				regDword("HKCU", adv, "Start_TrackDocs", 1)
				regDword("HKCU", adv, "Start_TrackProgs", 1)
				regDel("HKLM", explorerPol, "HideRecommendedSection")
				regDel("HKCU", explorerPol, "HideRecommendedSection")
				regDel("HKLM", `SOFTWARE\Microsoft\PolicyManager\current\device\Start`, "HideRecommendedSection")
			},
			applied: func() bool { return dwordIs("HKCU", adv, "Start_IrisRecommendations", 0) }},
		{ID: "smallicons", Group: gStart, Name: "Мелкие значки на панели задач", On: true, explorer: true,
			Desc: "Включает «Показывать маленькие кнопки панели задач: всегда». Панель становится ниже, на экране больше места. Работает в Windows 11 24H2 и новее и в Windows 10.",
			apply: applySmallIcons, revert: revertSmallIcons, applied: smallIconsOn},
		{ID: "emptytaskbar", Group: gStart, Name: "Пустая панель задач", On: false, explorer: true,
			Desc: "Открепляет всё, что Windows закрепила сама: Edge, Store, Проводник. Свои программы закрепите потом сами. Откат возвращает прежний набор.",
			apply: applyEmptyTaskbar, revert: revertEmptyTaskbar, applied: emptyTaskbarOn},
		{ID: "hidesearch", Group: gStart, Name: "Без строки поиска на панели задач", On: true,
			Desc:    "Поиск по-прежнему работает: нажмите Пуск и начните печатать или Win+S.",
			apply:   func() { regDword("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Search`, "SearchboxTaskbarMode", 0) },
			revert:  func() { regDword("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Search`, "SearchboxTaskbarMode", 2) },
			applied: func() bool { return dwordIs("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Search`, "SearchboxTaskbarMode", 0) }},
		{ID: "hidewidgets", Group: gStart, Name: "Без виджетов погоды и новостей", On: true,
			Desc: "Убирает кнопку виджетов слева на панели задач и запрещает им работать в фоне.",
			apply: func() {
				regDword("HKCU", adv, "TaskbarDa", 0)
				regDword("HKLM", `SOFTWARE\Policies\Microsoft\Dsh`, "AllowNewsAndInterests", 0)
			},
			revert: func() {
				regDword("HKCU", adv, "TaskbarDa", 1)
				regDel("HKLM", `SOFTWARE\Policies\Microsoft\Dsh`, "AllowNewsAndInterests")
			},
			applied: func() bool { return dwordIs("HKCU", adv, "TaskbarDa", 0) }},
		{ID: "hidetaskview", Group: gStart, Name: "Без кнопки «Представление задач»", On: true,
			Desc:    "Убирает кнопку виртуальных рабочих столов. Win+Tab работает как раньше.",
			apply:   func() { regDword("HKCU", adv, "ShowTaskViewButton", 0) },
			revert:  func() { regDword("HKCU", adv, "ShowTaskViewButton", 1) },
			applied: func() bool { return dwordIs("HKCU", adv, "ShowTaskViewButton", 0) }},

		{ID: "wallpaper", Group: gDesk, Name: "Обои KERNEL", On: true,
			Desc:  "Чёрные обои с логотипом KERNEL и ссылкой на Telegram-канал, 4K, чёткие на любом мониторе. На вертикальном мониторе логотип не обрежется. Откат возвращает прежние обои.",
			apply: applyKernelWallpaper, revert: revertKernelWallpaper, applied: kernelWallpaperOn},
		{ID: "cleandesktop", Group: gDesk, Name: "Пустой рабочий стол", On: true, explorer: true,
			Desc: "Убирает системные значки: Корзину, «Этот компьютер», Сеть, папку пользователя. Корзина переезжает в Пуск. Ваши файлы и ярлыки не трогаются.",
			apply: func() {
				for _, g := range []string{guidRecycle, guidThisPC, guidUser, guidNetwork, guidCPanel, guidSpot} {
					hideDesktopIcon(g, 1)
				}
				pinRecycleToStart()
			},
			revert: func() {
				for _, g := range []string{guidRecycle, guidThisPC} {
					hideDesktopIcon(g, 0)
				}
			},
			applied: func() bool {
				return dwordIs("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\HideDesktopIcons\NewStartPanel`, guidRecycle, 1)
			}},
		{ID: "darkmode", Group: gView, Name: "Тёмная тема", On: true,
			Desc: "Система и приложения в тёмном режиме.",
			apply: func() {
				p := `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`
				regDword("HKCU", p, "AppsUseLightTheme", 0)
				regDword("HKCU", p, "SystemUsesLightTheme", 0)
			},
			revert: func() {
				p := `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`
				regDword("HKCU", p, "AppsUseLightTheme", 1)
				regDword("HKCU", p, "SystemUsesLightTheme", 1)
			},
			applied: func() bool {
				return dwordIs("HKCU", `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme", 0)
			}},
		{ID: "fileext", Group: gView, Name: "Показывать расширения файлов", On: true, explorer: true,
			Desc:    "Видно .exe, .txt, .jpg в именах файлов, то есть что именно вы открываете.",
			apply:   func() { regDword("HKCU", adv, "HideFileExt", 0) },
			revert:  func() { regDword("HKCU", adv, "HideFileExt", 1) },
			applied: func() bool { return dwordIs("HKCU", adv, "HideFileExt", 0) }},
		{ID: "classicmenu", Group: gView, Name: "Полное меню по правому клику", On: true, explorer: true,
			Desc: "Как в Windows 10: сразу все пункты, без «Показать дополнительные параметры».",
			apply: func() {
				reg("add", `HKCU\SOFTWARE\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32`, "/ve", "/t", "REG_SZ", "/d", "", "/f")
			},
			revert: func() {
				run("reg.exe", "delete", `HKCU\SOFTWARE\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}`, "/f")
			},
			applied: func() bool {
				_, err := run("reg.exe", "query", `HKCU\SOFTWARE\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32`)
				return err == nil
			}},
	}
}

func apiFreshList() []map[string]interface{} {
	res := []map[string]interface{}{}
	for _, f := range freshDefs() {
		on := false
		if f.applied != nil {
			on = f.applied()
		}
		res = append(res, map[string]interface{}{
			"id": f.ID, "group": f.Group, "name": f.Name, "desc": f.Desc, "on": on, "applied": on, "rec": f.On,
		})
	}
	return res
}

// Двустороннее применение: что отмечено — применяем, что НЕ отмечено — откатываем.
// Так состояние системы всегда совпадает с тумблерами.
func apiFreshApply(ids []string) Result {
	checked := map[string]bool{}
	for _, id := range ids {
		checked[id] = true
	}
	logLine("INFO", "=== Чистый старт: синхронизация ===")
	changed, needExplorer := 0, false
	for _, f := range freshDefs() {
		nowOn := f.applied != nil && f.applied()
		want := checked[f.ID]
		if want == nowOn {
			continue // уже в нужном состоянии
		}
		if want {
			safe("Включаю: "+f.Name, f.apply)
		} else if f.revert != nil {
			safe("Выключаю: "+f.Name, f.revert)
		} else {
			continue
		}
		changed++
		if f.explorer {
			needExplorer = true
		}
	}
	if needExplorer {
		restartExplorer()
	}
	if changed == 0 {
		return okR("Всё уже в выбранном состоянии. Менять нечего.")
	}
	return okR("Готово. Изменено пунктов: " + itoa2(changed) + ". Состояние сохранено.")
}

func itoa2(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	b := []byte{}
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

func restartExplorer() {
	run("taskkill", "/f", "/im", "explorer.exe")
	exec.Command(os.Getenv("WINDIR") + `\\explorer.exe`).Start()
}

// Создаёт ярлык «Корзина» в меню Пуск (в списке приложений) — открывает папку корзины.
// Это надёжный способ держать корзину в Пуске, т.к. закрепление-плитку Windows 11 скриптом менять не даёт.
func pinRecycleToStart() {
	progData := os.Getenv("ProgramData")
	if progData == "" {
		progData = `C:\ProgramData`
	}
	lnk := recycleLnkPath()
	_ = progData
	explorer := filepath.Join(os.Getenv("WINDIR"), "explorer.exe")
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	ps("$s=(New-Object -ComObject WScript.Shell).CreateShortcut('" + esc(lnk) + "');" +
		"$s.TargetPath='" + esc(explorer) + "';" +
		"$s.Arguments='shell:RecycleBinFolder';" +
		"$s.IconLocation='" + esc(os.Getenv("WINDIR")+`\System32\imageres.dll`) + ",-54';" +
		"$s.Save()")
	logLine("OK", "Корзина добавлена в меню Пуск (список приложений)")
}
