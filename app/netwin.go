//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ---------- DNS (active physical adapters, reversible) ----------

const dnsApplyPS = `
$prev = @()
Get-NetAdapter -Physical | Where-Object Status -eq 'Up' | ForEach-Object {
  $g = $_.InterfaceGuid
  $ns = (Get-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\$g" -Name NameServer -ErrorAction SilentlyContinue).NameServer
  $prev += [pscustomobject]@{ i = $_.ifIndex; ns = "$ns" }
  Set-DnsClientServerAddress -InterfaceIndex $_.ifIndex -ServerAddresses $env:ARDENT_DNS.Split(',')
}
Clear-DnsClientCache
ConvertTo-Json -Compress -InputObject @($prev)
`

const dnsRestorePS = `
$prev = $env:ARDENT_PREV | ConvertFrom-Json
foreach ($p in $prev) {
  if ([string]::IsNullOrWhiteSpace($p.ns)) { Set-DnsClientServerAddress -InterfaceIndex $p.i -ResetServerAddresses }
  else { Set-DnsClientServerAddress -InterfaceIndex $p.i -ServerAddresses ($p.ns -split '[ ,]+') }
}
Clear-DnsClientCache
`

func runPS(script string, env ...string) (string, error) {
	c := psCmd(script)
	c.Env = append(c.Environ(), env...)
	out, err := c.CombinedOutput()
	return string(out), err
}

func applyDNS(name string) (string, error) {
	var s *dnsServer
	for i := range dnsServers {
		if dnsServers[i].Name == name {
			s = &dnsServers[i]
		}
	}
	if s == nil {
		return "", fmt.Errorf(tr("DNS inconnu"))
	}
	out, err := runPS(dnsApplyPS, "ARDENT_DNS="+s.Primary+","+s.Secondary)
	if err != nil {
		return "", fmt.Errorf(tr("Windows a refusé le changement de DNS"))
	}
	out = strings.TrimSpace(out[strings.LastIndex(out, "\n")+1:])
	if _, had := bk.get("dns_prev"); !had && strings.HasPrefix(out, "[") {
		bk.set("dns_prev", out) // keep the ORIGINAL settings only
	}
	bk.set("dns_name", s.Name)
	return fmt.Sprintf(tr("DNS %v appliqué"), s.Name), nil
}

func restoreDNS() (string, error) {
	prev, ok := bk.get("dns_prev")
	if !ok {
		return tr("Le DNS n'a pas été modifié par Ardent Opti"), nil
	}
	var check []map[string]any
	if json.Unmarshal([]byte(prev), &check) != nil {
		return "", fmt.Errorf(tr("sauvegarde DNS illisible"))
	}
	if _, err := runPS(dnsRestorePS, "ARDENT_PREV="+prev); err != nil {
		return "", fmt.Errorf(tr("Windows a refusé la restauration du DNS"))
	}
	bk.set("dns_prev", "")
	bk.set("dns_name", "")
	return tr("DNS d'origine rétabli"), nil
}

// ---------- GPU driver age ----------

type driverInfo struct {
	GPU, Version, Vendor string
	Date                 time.Time
}

func gpuDriver() driverInfo {
	var best driverInfo
	var bestMem uint64
	for i := 0; i < 20; i++ {
		k := fmt.Sprintf(`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\%04d`, i)
		name := regStr(k, "DriverDesc")
		if name == "" {
			continue
		}
		mem := regUint(k, "HardwareInformation.qwMemorySize")
		if mem == 0 {
			mem = regUint(k, "HardwareInformation.MemorySize")
		}
		if best.GPU != "" && mem <= bestMem {
			continue
		}
		bestMem = mem
		best = driverInfo{GPU: shortName(name), Version: regStr(k, "DriverVersion"), Vendor: regStr(k, "ProviderName")}
		if d := regStr(k, "DriverDate"); d != "" { // "m-d-yyyy"
			if t, err := time.Parse("1-2-2006", d); err == nil {
				best.Date = t
			}
		}
	}
	return best
}

func driverURL(d driverInfo) string {
	g := strings.ToLower(d.GPU + " " + d.Vendor)
	switch {
	case strings.Contains(g, "nvidia") || strings.Contains(g, "geforce") || strings.Contains(g, "rtx") || strings.Contains(g, "gtx"):
		return "https://www.nvidia.com/fr-fr/drivers/"
	case strings.Contains(g, "intel") || strings.Contains(g, "arc") || strings.Contains(g, "uhd"):
		return "https://www.intel.fr/content/www/fr/fr/download-center/home.html"
	}
	return "https://www.amd.com/fr/support/download/drivers.html"
}

const amdChipsetURL = "https://www.amd.com/fr/support/download/drivers.html"

func openURL(u string) {
	if strings.HasPrefix(u, "https://") { // only our own hard-coded official links
		pShellExecuteW.Call(0, ptr(u16("open")), ptr(u16(u)), 0, 0, 1)
	}
}
