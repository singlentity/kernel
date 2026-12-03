package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

/* ===== Сведения о железе напрямую из Windows, без PowerShell =====
   PowerShell + WMI отвечал 1–2 секунды; реестр, SMBIOS и WinAPI отвечают за миллисекунды. */

var (
	hwOnce  sync.Once
	hwCache hwInfo
)

// Железо не меняется, пока программа открыта: читаем один раз
func readHw() hwInfo {
	hwOnce.Do(func() { hwCache = hwInfo{Ram: smbiosRam(), Gpu: gpuList()} })
	return hwCache
}

/* ---------- Видеокарты: активные адаптеры + дата драйвера из реестра ---------- */

const displayClass = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

func gpuList() []hwGpu {
	// дата драйвера по названию (из ключей класса «Видеоадаптеры»)
	dates := map[string]string{}
	for _, sk := range regSubKeys("HKLM", displayClass) {
		p := displayClass + `\` + sk
		name, ok := regReadString("HKLM", p, "DriverDesc")
		if !ok {
			continue
		}
		if d, ok := regReadString("HKLM", p, "DriverDate"); ok { // формат M-D-YYYY
			f := strings.Split(d, "-")
			if len(f) == 3 {
				m, _ := strconv.Atoi(f[0])
				dd, _ := strconv.Atoi(f[1])
				dates[strings.ToLower(name)] = fmt.Sprintf("%s-%02d-%02d", f[2], m, dd)
			}
		}
	}
	var res []hwGpu
	seen := map[string]bool{}
	for i := uint32(0); ; i++ {
		var d displayDevice
		d.Cb = uint32(unsafe.Sizeof(d))
		if r, _, _ := pEnumDisplayDevices.Call(0, uintptr(i), uintptr(unsafe.Pointer(&d)), 0); r == 0 {
			break
		}
		name := strings.TrimSpace(syscall.UTF16ToString(d.DeviceString[:]))
		id := syscall.UTF16ToString(d.DeviceID[:])
		low := strings.ToLower(name)
		if name == "" || seen[low] || !strings.HasPrefix(strings.ToUpper(id), "PCI") {
			continue
		}
		seen[low] = true
		res = append(res, hwGpu{Name: name, PNPDeviceID: id, DriverDate: dates[low]})
	}
	return res
}

/* ---------- Память: таблица SMBIOS (то же, что отдаёт WMI Win32_PhysicalMemory) ---------- */

var pGetFirmwareTable = syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")

func smbiosRam() []hwRam {
	const rsmb = 0x52534D42 // 'RSMB'
	n, _, _ := pGetFirmwareTable.Call(rsmb, 0, 0, 0)
	if n == 0 {
		return nil
	}
	buf := make([]byte, n)
	pGetFirmwareTable.Call(rsmb, 0, uintptr(unsafe.Pointer(&buf[0])), n)
	if len(buf) < 8 {
		return nil
	}
	tbl := buf[8:]
	var res []hwRam
	for i := 0; i+4 <= len(tbl); {
		typ, ln := tbl[i], int(tbl[i+1])
		if ln < 4 || i+ln > len(tbl) {
			break
		}
		f := tbl[i : i+ln]
		// строки структуры идут после форматированной части, конец — двойной ноль
		k := i + ln
		for k+1 < len(tbl) && !(tbl[k] == 0 && tbl[k+1] == 0) {
			k++
		}
		var strs []string
		if k > i+ln {
			strs = strings.Split(string(tbl[i+ln:k]), "\x00")
		}
		j := k + 2
		str := func(idx byte) string {
			if idx == 0 || int(idx) > len(strs) {
				return ""
			}
			return strings.TrimSpace(strs[idx-1])
		}
		if typ == 17 && ln >= 0x1B {
			size := binary.LittleEndian.Uint16(f[0x0C:])
			if size != 0 && size != 0xFFFF { // 0 — слот пустой
				r := hwRam{SMBIOSMemoryType: int(f[0x12]), Speed: int(binary.LittleEndian.Uint16(f[0x15:])), PartNumber: str(f[0x1A])}
				if ln >= 0x22 {
					r.ConfiguredClockSpeed = int(binary.LittleEndian.Uint16(f[0x20:]))
				}
				if r.Speed == 0xFFFF && ln >= 0x58 { // SMBIOS 3.3+: расширенная скорость
					r.Speed = int(binary.LittleEndian.Uint32(f[0x54:]))
				}
				if r.ConfiguredClockSpeed == 0xFFFF && ln >= 0x5C {
					r.ConfiguredClockSpeed = int(binary.LittleEndian.Uint32(f[0x58:]))
				}
				res = append(res, r)
			}
		}
		if typ == 127 { // конец таблицы
			break
		}
		i = j
	}
	return res
}

/* ---------- Объём памяти и Windows ---------- */

func installedRamGB() int {
	var kb uint64
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetPhysicallyInstalledSystemMemory").Call(uintptr(unsafe.Pointer(&kb)))
	if r == 0 || kb == 0 {
		return 0
	}
	return int((kb + 512*1024) / (1024 * 1024))
}

func windowsName() (string, string) {
	const cv = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	name, _ := regReadString("HKLM", cv, "ProductName")
	build, _ := regReadString("HKLM", cv, "CurrentBuild")
	ver, _ := regReadString("HKLM", cv, "DisplayVersion")
	if b, _ := strconv.Atoi(build); b >= 22000 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1) // ProductName у Windows 11 по-прежнему «Windows 10»
	}
	return strings.TrimSpace(strings.TrimPrefix(name, "Microsoft ")), ver
}
