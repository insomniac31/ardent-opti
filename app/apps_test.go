package main

import "testing"

func TestClassifyApp(t *testing.T) {
	cases := []struct {
		name, pkg, pub string
		want           int
	}{
		{"Microsoft Visual C++ 2015-2022 Redistributable (x64)", "", "Microsoft Corporation", verdictKeep},
		{"Microsoft .NET Runtime - 8.0.11 (x64)", "", "Microsoft Corporation", verdictKeep},
		{"Paint.NET", "", "dotPDN LLC", verdictSafe},
		{"AMD Software", "", "Advanced Micro Devices, Inc.", verdictKeep},
		{"Realtek Audio Driver", "", "Realtek Semiconductor Corp.", verdictKeep},
		{"Easy Anti-Cheat", "", "Epic Games, Inc.", verdictKeep},
		{"Microsoft Store", "Microsoft.WindowsStore", "Microsoft Corporation", verdictKeep},
		{"Driver Booster 11", "", "IObit", verdictBloat},
		{"Candy Crush Saga", "king.com.CandyCrushSaga", "king.com", verdictBloat},
		{"Météo", "Microsoft.BingWeather", "Microsoft Corporation", verdictBloat},
		{"McAfee LiveSafe", "", "McAfee, LLC", verdictBloat},
		{"Steam", "", "Valve Corporation", verdictSafe},
		{"Discord", "", "Discord Inc.", verdictSafe},
	}
	for _, c := range cases {
		if got, _ := classifyApp(c.name, c.pkg, c.pub); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestAppxName(t *testing.T) {
	for in, want := range map[string]string{
		"Microsoft.BingWeather":         "Météo",
		"Microsoft.MixedReality.Portal": "Portal",
		"SpotifyAB.SpotifyMusic":        "Spotify Music",
		"Microsoft.XboxGameOverlay":     "Xbox Game Overlay",
	} {
		if got := appxName(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestUninstallCmd(t *testing.T) {
	cases := []struct{ un, quiet, exe, line string }{
		{`MsiExec.exe /I{12345678-1234-1234-1234-123456789ABC}`, "", "msiexec.exe", `msiexec.exe /x {12345678-1234-1234-1234-123456789ABC} /qn /norestart`},
		{`"C:\Program Files\Steam\uninstall.exe"`, "", `C:\Program Files\Steam\uninstall.exe`, `"C:\Program Files\Steam\uninstall.exe"`},
		{`C:\Program Files\7-Zip\Uninstall.exe /S`, "", `C:\Program Files\7-Zip\Uninstall.exe`, `"C:\Program Files\7-Zip\Uninstall.exe" /S`},
		{`"C:\a\un.exe"`, `"C:\a\un.exe" /SILENT`, `C:\a\un.exe`, `"C:\a\un.exe" /SILENT`},
		{`"C:\broken`, "", "", ""},
		{"", "", "", ""},
	}
	for _, c := range cases {
		exe, line, _ := uninstallCmd(c.un, c.quiet)
		if exe != c.exe || line != c.line {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", c.un, exe, line, c.exe, c.line)
		}
	}
}

func TestDriveOf(t *testing.T) {
	for _, c := range [][2]string{
		{`D:\SteamLibrary\steamapps\common\GTA V`, "D:"},
		{`"e:\Games\uninstall.exe" /S`, "E:"},
		{`MsiExec.exe /X{12345678-1234-1234-1234-123456789ABC}`, ""},
		{``, ""},
	} {
		if got := driveOf(c[0]); got != c[1] {
			t.Errorf("%q: got %q, want %q", c[0], got, c[1])
		}
	}
	if got := driveOf("", `C:\Program Files\App\app.exe,0`); got != "C:" {
		t.Errorf("fallback path: got %q", got)
	}
}
