package main

import (
	"os"
	"path/filepath"
)

// exePath é o caminho do .exe em execução (o Firewall libera por caminho).
func exePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe, nil
}

// fwState é o que a verificação do Firewall descobriu.
type fwState int

const (
	fwUnknown    fwState = iota // não deu para saber (ou não é Windows): não avisa
	fwOK                        // liberado (ou Firewall desligado)
	fwBlocked                   // existe regra de bloqueio (a pessoa clicou em Cancelar)
	fwNotAllowed                // nenhuma regra libera o programa na rede atual
)

type fwResult struct {
	State         fwState
	PublicNetwork bool   // o PC está numa rede marcada como "Pública"
	HasRule       bool   // existe alguma regra (de qualquer rede) para o .exe
	Msg           string // aviso pronto (Linux); vazio = o texto do Windows abaixo
}

// message é o texto da barra de aviso ("" = nada a avisar).
func (r fwResult) message() string {
	if r.State == fwOK || r.State == fwUnknown {
		return ""
	}
	if r.Msg != "" {
		return r.Msg
	}
	switch r.State {
	case fwBlocked:
		return "O Firewall do Windows está bloqueando o programa: os aparelhos não vão conseguir conectar."
	case fwNotAllowed:
		if r.PublicNetwork {
			return "O Firewall do Windows não liberou o programa nesta rede (marcada como Pública): os aparelhos não vão conseguir conectar."
		}
		return "O Firewall do Windows não liberou o programa nesta rede: os aparelhos não vão conseguir conectar."
	}
	return ""
}
