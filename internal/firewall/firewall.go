// Package firewall confere se o firewall do sistema deixa os aparelhos
// conectarem na porta do programa e ajuda a liberar (Windows e Linux).
package firewall

// State é o que a verificação do Firewall descobriu.
type State int

const (
	Unknown    State = iota // não deu para saber (ou não é Windows): não avisa
	OK                      // liberado (ou Firewall desligado)
	Blocked                 // existe regra de bloqueio (a pessoa clicou em Cancelar)
	NotAllowed              // nenhuma regra libera o programa na rede atual
)

// Result é o resultado de uma verificação.
type Result struct {
	State         State
	PublicNetwork bool   // o PC está numa rede marcada como "Pública"
	HasRule       bool   // existe alguma regra (de qualquer rede) para o .exe
	Msg           string // aviso pronto (Linux); vazio = o texto do Windows abaixo
}

// Message é o texto da barra de aviso ("" = nada a avisar).
func (r Result) Message() string {
	if r.State == OK || r.State == Unknown {
		return ""
	}
	if r.Msg != "" {
		return r.Msg
	}
	switch r.State {
	case Blocked:
		return "O Firewall do Windows está bloqueando o programa: os aparelhos não vão conseguir conectar."
	case NotAllowed:
		if r.PublicNetwork {
			return "O Firewall do Windows não liberou o programa nesta rede (marcada como Pública): os aparelhos não vão conseguir conectar."
		}
		return "O Firewall do Windows não liberou o programa nesta rede: os aparelhos não vão conseguir conectar."
	}
	return ""
}
