package main

import "testing"

func TestCacheBand(t *testing.T) {
	now := int64(1_000_000)
	casos := []struct {
		exp, ttl int64
		want     string
	}{
		{now + 3000, 3600, "●"},
		{now + 1800, 3600, "◑"}, // exatamente 50% é atenção
		{now + 720, 3600, "◔"},  // exatamente 20% é crítico
		{now + 1, 3600, "◔"},
		{now, 3600, "○"},
		{now - 10, 300, "○"},
	}
	for _, c := range casos {
		if got := cacheBand(c.exp, c.ttl, now); got != c.want {
			t.Errorf("cacheBand(%d, %d) = %q, quer %q", c.exp-now, c.ttl, got, c.want)
		}
	}
}

func TestAgedCacheValue(t *testing.T) {
	now := int64(1_000_000)
	// quente -> atenção: troca só o glifo
	if got, ok := agedCacheValue("● CH98.0% 14:32", now+1000, 3600, now); !ok || got != "◑ CH98.0% 14:32" {
		t.Fatalf("atenção: %q %v", got, ok)
	}
	// mesma faixa: nada a publicar
	if _, ok := agedCacheValue("◑ CH98.0% 14:32", now+1000, 3600, now); ok {
		t.Fatal("mesma faixa não deveria republicar")
	}
	// expirou: glifo frio e horário vira "frio"
	if got, ok := agedCacheValue("◔ CH98.0% 14:32", now-5, 3600, now); !ok || got != "○ CH98.0% frio" {
		t.Fatalf("frio: %q %v", got, ok)
	}
	// valor sem glifo (pi, formato antigo): não mexe
	if _, ok := agedCacheValue("CH66.0%", now+1000, 3600, now); ok {
		t.Fatal("valor sem glifo não deveria ser reescrito")
	}
}

func TestAgeCacheOnce(t *testing.T) {
	now := int64(1_000_000)
	snap := map[string]map[string]string{
		"w1:p1": {"cache": "● CH98.0% 14:32", "cache_exp": "1001000", "cache_ttl": "3600"}, // 27%: vira atenção
		"w1:p2": {"cache": "CH66.0%"},                                                      // pi, sem TTL
		"w1:p3": {"cache": "● CH90.0% 15:00", "cache_exp": "1003000", "cache_ttl": "3600"}, // 83%: fica
	}
	var got []string
	report := func(pane, value string) error { got = append(got, pane+"="+value); return nil }
	n := ageCacheOnce(now, func() map[string]map[string]string { return snap }, report)
	if n != 1 || len(got) != 1 || got[0] != "w1:p1=◑ CH98.0% 14:32" {
		t.Fatalf("esperava só w1:p1 em atenção, veio n=%d %v", n, got)
	}
}

// O JSON do Claude traz o TTL como "1h" ou "5m" (ou número em segundos): o
// cache_ttl do token pode chegar em qualquer das formas e vira segundos.
func TestAgeCacheOnceTTLComUnidade(t *testing.T) {
	now := int64(1_000_000)
	snap := map[string]map[string]string{
		"w1:p1": {"cache": "● CH98.0% 14:32", "cache_exp": "1001000", "cache_ttl": "1h"},  // 27% de 3600: atenção
		"w1:p2": {"cache": "● CH98.0% 14:32", "cache_exp": "1000100", "cache_ttl": "5m"},  // 33% de 300: atenção
		"w1:p3": {"cache": "● CH90.0% 15:00", "cache_exp": "1003000", "cache_ttl": "1h"},  // 83%: fica
		"w1:p4": {"cache": "● CH90.0% 15:00", "cache_exp": "1003000", "cache_ttl": "xyz"}, // inválido: ignora
	}
	got := map[string]string{}
	report := func(pane, value string) error { got[pane] = value; return nil }
	n := ageCacheOnce(now, func() map[string]map[string]string { return snap }, report)
	if n != 2 || got["w1:p1"] != "◑ CH98.0% 14:32" || got["w1:p2"] != "◑ CH98.0% 14:32" {
		t.Fatalf("esperava p1 e p2 em atenção, veio n=%d %v", n, got)
	}
}

func TestAgeCacheOnceGuardDeCorrida(t *testing.T) {
	now := int64(1_000_000)
	old := map[string]map[string]string{"w1:p1": {"cache": "● CH98.0% 14:32", "cache_exp": "1001000", "cache_ttl": "3600"}}
	// Entre a leitura e a escrita o agente publicou uma geração nova
	novo := map[string]map[string]string{"w1:p1": {"cache": "● CH99.0% 15:40", "cache_exp": "1003600", "cache_ttl": "3600"}}
	calls := 0
	read := func() map[string]map[string]string {
		calls++
		if calls == 1 {
			return old
		}
		return novo
	}
	reported := false
	n := ageCacheOnce(now, read, func(string, string) error { reported = true; return nil })
	if n != 0 || reported {
		t.Fatal("não deveria sobrescrever a geração nova do agente")
	}
}
