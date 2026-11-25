package main

import (
	"log"
	"strconv"
	"strings"
	"time"
)

// Glifos das faixas do token `cache` (ADR-022, emenda de 2026-09-24). A
// sidebar do Herdr colore pelo glifo porque `rules` só olham o texto do token.
var cacheGlyphs = []string{"●", "◑", "◔", "○"}

// cacheBand devolve o glifo da faixa pela fração do TTL restante. Mesma regra
// do cache_band() da statusline do Claude.
func cacheBand(exp, ttl, now int64) string {
	rem := exp - now
	switch {
	case rem <= 0:
		return "○"
	case rem*100 <= 20*ttl:
		return "◔"
	case rem*100 <= 50*ttl:
		return "◑"
	default:
		return "●"
	}
}

// agedCacheValue reescreve o valor quando a faixa mudou desde o último render
// do agente. Valor sem glifo (pi, sem TTL) nunca é tocado.
func agedCacheValue(value string, exp, ttl, now int64) (string, bool) {
	glyph, rest, ok := strings.Cut(value, " ")
	if !ok || !isCacheGlyph(glyph) {
		return "", false
	}
	want := cacheBand(exp, ttl, now)
	if want == glyph {
		return "", false
	}
	if want == "○" {
		// "CH98.0% 14:32" -> "CH98.0% frio"
		if pct, _, found := strings.Cut(rest, " "); found {
			rest = pct + " frio"
		}
	}
	return want + " " + rest, true
}

func isCacheGlyph(s string) bool {
	for _, g := range cacheGlyphs {
		if s == g {
			return true
		}
	}
	return false
}

// parseCacheTTL normaliza o TTL do cache para segundos: aceita número puro
// ("3600"), "1h" e "5m", as formas que o JSON do Claude traz.
func parseCacheTTL(s string) (int64, error) {
	unit := int64(1)
	switch {
	case strings.HasSuffix(s, "h"):
		unit, s = 3600, strings.TrimSuffix(s, "h")
	case strings.HasSuffix(s, "m"):
		unit, s = 60, strings.TrimSuffix(s, "m")
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n * unit, err
}

// ageCacheTokens envelhece o token `cache` de todos os panes locais: lê o
// `herdr pane list` a cada intervalo e publica só quando alguma faixa muda.
// Roda no processo principal do tray (vivo desde o logon).
func ageCacheTokens(interval time.Duration, read func() map[string]map[string]string, report func(pane, value string) error) {
	for range time.Tick(interval) {
		ageCacheOnce(time.Now().Unix(), read, report)
	}
}

// ageCacheOnce é uma passada do loop, separada para teste. Devolve quantos
// panes foram republicados.
func ageCacheOnce(now int64, read func() map[string]map[string]string, report func(pane, value string) error) int {
	published := 0
	for pane, tokens := range read() {
		exp, err1 := strconv.ParseInt(tokens["cache_exp"], 10, 64)
		ttl, err2 := parseCacheTTL(tokens["cache_ttl"])
		if err1 != nil || err2 != nil || ttl <= 0 {
			continue
		}
		value, ok := agedCacheValue(tokens["cache"], exp, ttl, now)
		if !ok {
			continue
		}
		// Guard de corrida (oracle, 2026-09-24): se o agente publicou uma
		// geração nova entre a leitura e agora, não sobrescrever com a velha
		fresh := read()[pane]
		if fresh["cache"] != tokens["cache"] || fresh["cache_exp"] != tokens["cache_exp"] {
			continue
		}
		if err := report(pane, value); err != nil {
			log.Printf("cache: envelhecer %s: %v", pane, err)
			continue
		}
		published++
	}
	return published
}

// reportCacheValue publica o valor envelhecido com source próprio, sem tocar
// em cache_exp/cache_ttl (donos: o produtor do agente).
func reportCacheValue(pane, value string) error {
	bin := herdrBinary()
	if bin == "" {
		return nil
	}
	cmd := newCmd(bin, "pane", "report-metadata", pane, "--source", "tray-cache-age", "--token", "cache="+value)
	if err := cmd.Start(); err != nil {
		return err
	}
	timer := time.AfterFunc(paneTokensTimeout, func() { _ = cmd.Process.Kill() })
	defer timer.Stop()
	return cmd.Wait()
}
