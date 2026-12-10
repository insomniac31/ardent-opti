package main

import (
	"regexp"
	"strings"
	"unicode"
)

// 0.6: installed apps manager — what is installed, how big, and whether it can go.

const (
	verdictBloat = iota // recommended to remove
	verdictSafe         // removable without consequences for Windows
	verdictKeep         // needed by Windows, drivers or games: never uninstalled from here
)

type appEntry struct {
	ID        string // "reg:<hive>|<key path>" or "appx:<PackageFullName>"
	Name      string
	Publisher string
	Size      int64 // bytes, 0 = unknown
	Verdict   int
	Why       string
	Store     bool
	Drive     string // "C:", "D:"… ("" = unknown)
}

type driveInfo struct {
	Letter      string // "C:"
	Label       string
	Free, Total int64
	System      bool // Windows is installed here
}

var drivePathRe = regexp.MustCompile(`^"?([A-Za-z]):\\`)

// driveOf returns the drive letter of the first path that has one ("D:"), else "".
func driveOf(paths ...string) string {
	for _, p := range paths {
		if m := drivePathRe.FindStringSubmatch(strings.TrimSpace(p)); m != nil {
			return strings.ToUpper(m[1]) + ":"
		}
	}
	return ""
}

type appRule struct {
	match   []string // lowercase substrings of name, package or publisher
	verdict int
	why     string
}

// First match wins, so "keep" rules come before the broad bloat ones.
var appRules = []appRule{
	{[]string{"driver booster", "driver easy", "iobit", "reimage", "segurazo", "bytefence", "webcompanion", "pc app store", "wave browser", "onelaunch", "shift browser"},
		verdictBloat, "Logiciel indésirable, souvent installé sans le vouloir."},
	{[]string{"visual c++", "vcredist", "vclibs", "redistributable", "microsoft.ui.xaml", "windows app runtime", "windowsappruntime", " .net", "microsoft.net", "dotnet", "directx", "webview2", "vulkan run", "openal", "physx"},
		verdictKeep, "Utilisée par Windows et tes jeux : la retirer casse des programmes."},
	{[]string{"easy anti-cheat", "easyanticheat", "battleye", "riot vanguard", "faceit", "xboxidentityprovider", "xbox identity", "xbox.tcui", "gaming services", "gamingservices"},
		verdictKeep, "Requis par tes jeux en ligne (anti-triche, compte Xbox)."},
	{[]string{"driver", "pilote", "chipset", "amd software", "radeon", "nvidia graphics", "nvidia app", "realtek", "intel(r)", "intel management", "synaptics", "elan "},
		verdictKeep, "Pilote ou outil matériel : sans lui, un composant peut mal marcher."},
	{[]string{"windowsstore", "microsoft store", "desktopappinstaller", "app installer", "sechealthui", "windows security", "sécurité windows", "update health", "microsoft edge", "windows sdk", "windows software development", "storepurchaseapp"},
		verdictKeep, "Composant de Windows : le retirer bloque mises à jour ou sécurité."},

	{[]string{"candy crush", "candycrush", "king.com", "bubble witch", "bubblewitch", "farmville", "hidden city", "march of empires", "royal match", "solitaire", "disney", "tiktok", "instagram", "facebook", "linkedin", "booking", "wildtangent", "mcafee", "norton", "clipchamp", "bingnews", "microsoft news", "getstarted", "officehub", "skypeapp", "mixedreality", "3dviewer", "3d viewer", "print3d", "windowsfeedbackhub", "feedback hub", "windowsmaps", "zunemusic", "zunevideo", "people", "cortana", "549981c3f5f10", "microsoftteams", "msteams", "powerautomate", "microsoftfamily", "todos", "copilot", "bingsearch", "bingweather", "gethelp", "devhome", "outlookforwindows", "quickassist", "journal"},
		verdictBloat, "Préinstallée et rarement utilisée : tu peux la supprimer."},
}

// classifyApp gives the verdict for an app from its name, package name and publisher.
func classifyApp(name, pkg, publisher string) (int, string) {
	s := strings.ToLower(name + " | " + pkg + " | " + publisher)
	for _, r := range appRules {
		for _, m := range r.match {
			if strings.Contains(s, m) {
				return r.verdict, r.why
			}
		}
	}
	return verdictSafe, "Installée par toi ou le fabricant : Windows n'en a pas besoin."
}

var appxNames = map[string]string{
	"Microsoft.WindowsCalculator": "Calculatrice", "Microsoft.Windows.Photos": "Photos", "Microsoft.ZuneMusic": "Lecteur multimédia",
	"Microsoft.ZuneVideo": "Films et TV", "Microsoft.BingNews": "Microsoft Actualités", "Microsoft.BingWeather": "Météo",
	"Microsoft.GetHelp": "Obtenir de l'aide", "Microsoft.Getstarted": "Astuces", "Microsoft.MicrosoftSolitaireCollection": "Microsoft Solitaire Collection",
	"Microsoft.MicrosoftOfficeHub": "Microsoft 365 (Office)", "Microsoft.WindowsFeedbackHub": "Hub de commentaires", "Microsoft.WindowsMaps": "Cartes",
	"Microsoft.People": "Contacts", "Microsoft.Todos": "Microsoft To Do", "Microsoft.PowerAutomateDesktop": "Power Automate",
	"Clipchamp.Clipchamp": "Clipchamp", "MicrosoftTeams": "Microsoft Teams (perso)", "MSTeams": "Microsoft Teams",
	"Microsoft.YourPhone": "Lien avec le mobile", "Microsoft.WindowsAlarms": "Alarmes et horloge", "Microsoft.WindowsSoundRecorder": "Magnétophone",
	"Microsoft.ScreenSketch": "Outil Capture", "Microsoft.WindowsNotepad": "Bloc-notes", "Microsoft.Paint": "Paint",
	"Microsoft.WindowsTerminal": "Terminal", "Microsoft.GamingApp": "Xbox", "Microsoft.XboxGamingOverlay": "Xbox Game Bar",
	"Microsoft.WindowsStore": "Microsoft Store", "Microsoft.DesktopAppInstaller": "Programme d'installation d'application",
	"Microsoft.SecHealthUI": "Sécurité Windows", "Microsoft.Copilot": "Copilot", "Microsoft.OutlookForWindows": "Outlook (nouveau)",
	"Microsoft.Windows.DevHome": "Dev Home", "Microsoft.MicrosoftStickyNotes": "Pense-bêtes", "Microsoft.WindowsCamera": "Caméra",
	"MicrosoftCorporationII.QuickAssist": "Assistance rapide", "Microsoft.BingSearch": "Recherche Bing", "Microsoft.549981C3F5F10": "Cortana",
	"Microsoft.MicrosoftJournal": "Journal", "MicrosoftCorporationII.MicrosoftFamily": "Microsoft Family", "Microsoft.SkypeApp": "Skype",
	"Microsoft.Xbox.TCUI": "Xbox TCUI", "Microsoft.XboxIdentityProvider": "Xbox Identity Provider", "Microsoft.GamingServices": "Gaming Services",
}

// appxName turns a package name into something readable ("Microsoft.BingWeather" → known name, else "Bing Weather").
func appxName(pkg string) string {
	if n, ok := appxNames[pkg]; ok {
		return n
	}
	s := pkg
	if i := strings.LastIndex(s, "."); i >= 0 && i < len(s)-1 {
		s = s[i+1:]
	}
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if i > 0 && unicode.IsUpper(r) && (unicode.IsLower(rs[i-1]) || i+1 < len(rs) && unicode.IsLower(rs[i+1])) && rs[i-1] != ' ' {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

var (
	msiGUID    = regexp.MustCompile(`\{[0-9A-Fa-f-]{36}\}`)
	appxFullRe = regexp.MustCompile(`^[A-Za-z0-9.\-_~]+$`)
	exeEndRe   = regexp.MustCompile(`(?i)\.exe\b`)
	hasMsiexec = regexp.MustCompile(`(?i)msiexec`)
)

// uninstallCmd turns a registry uninstall string into (program, full command line).
// Windows Installer entries become a silent "msiexec /x {GUID} /qn /norestart".
func uninstallCmd(uninstall, quiet string) (exe, cmdline string, silent bool) {
	if hasMsiexec.MatchString(uninstall) {
		if g := msiGUID.FindString(uninstall); g != "" {
			return "msiexec.exe", "msiexec.exe /x " + g + " /qn /norestart", true
		}
	}
	s := strings.TrimSpace(uninstall)
	if q := strings.TrimSpace(quiet); q != "" {
		s, silent = q, true
	}
	if s == "" {
		return "", "", false
	}
	if s[0] == '"' {
		if i := strings.IndexByte(s[1:], '"'); i >= 0 {
			return s[1 : i+1], s, silent
		}
		return "", "", false
	}
	if loc := exeEndRe.FindStringIndex(s); loc != nil {
		exe = s[:loc[1]]
		return exe, `"` + exe + `"` + s[loc[1]:], silent
	}
	exe, _, _ = strings.Cut(s, " ")
	return exe, s, silent
}
