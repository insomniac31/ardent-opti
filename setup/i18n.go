package main

// setupEN is set from the Windows language at startup.
var setupEN bool

var setupDict = map[string]string{
	"Installation": "Setup", "Bienvenue": "Welcome", "Options": "Options", "Terminé": "Done",
	"Bienvenue dans Ardent Opti": "Welcome to Ardent Opti", "Mettre à jour Ardent Opti": "Update Ardent Opti",
	"L'optimiseur gratuit qui booste tes FPS, réduit les lags et garde ton PC au frais.": "The free optimizer that boosts your FPS, cuts lag and keeps your PC cool.",
	"Plus de FPS en un clic": "More FPS in one click",
	"Profils Performance, Équilibré et Frais, ou chaque réglage un par un.": "Performance, Balanced and Cool profiles, or every setting one by one.",
	"Conseils adaptés à ta config":                                          "Tips for your hardware",
	"Écran, mémoire, températures, double GPU : tout est analysé.":          "Display, memory, temperatures, dual GPU: everything is analyzed.",
	"Overlay en jeu": "In-game overlay", "FPS, 1% low, ping et températures par-dessus tes parties.": "FPS, 1% low, ping and temperatures over your games.",
	"100 % réversible": "100% reversible", "Tes réglages d'origine sont sauvegardés, restauration en un clic.": "Your original settings are backed up, one-click restore.",
	"Continuer": "Continue", "Options d'installation": "Install options",
	"Ardent Opti s'installe pour ton compte Windows, sans droits administrateur.": "Ardent Opti installs for your Windows account, no administrator rights needed.",
	"Dossier d'installation": "Install folder", "Parcourir": "Browse", "Raccourci sur le Bureau": "Desktop shortcut",
	"Pour lancer Ardent Opti rapidement.": "To start Ardent Opti quickly.", "Raccourci dans le menu Démarrer": "Start menu shortcut",
	"Retrouve l'appli en tapant « Ardent ».": "Find the app by typing “Ardent”.", "Installer": "Install", "Mettre à jour": "Update",
	"Retour": "Back", "Installation en cours": "Installing", "Quelques secondes, ne ferme pas cette fenêtre.": "A few seconds, don't close this window.",
	"Préparation du dossier": "Preparing the folder", "Copie d'Ardent Opti": "Copying Ardent Opti", "Création des raccourcis": "Creating shortcuts",
	"Enregistrement dans Windows": "Registering with Windows", "Ardent Opti est installé": "Ardent Opti is installed",
	"Lance l'appli et clique sur « Tout optimiser » pour commencer.":                                                                            "Start the app and click “Optimize all” to begin.",
	"Au lancement, Windows demande l'autorisation administrateur : c'est normal, elle sert à appliquer les optimisations et à mesurer les FPS.": "When it starts, Windows asks for administrator permission: that's normal, it's needed to apply optimizations and measure FPS.",
	"Lancer Ardent Opti maintenant": "Start Ardent Opti now", "Terminer": "Finish",
}

func str(s string) string {
	if setupEN {
		if en, ok := setupDict[s]; ok {
			return en
		}
		if len(s) > 8 && s[:8] == "Version " {
			return s
		}
		if len(s) > 10 && s[:10] == "Gratuit · " {
			return "Free · " + s[10:]
		}
	}
	return s
}
