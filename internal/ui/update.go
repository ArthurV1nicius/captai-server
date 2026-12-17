package ui

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ArthurV1nicius/captai-server/internal/app"
	"github.com/ArthurV1nicius/captai-server/internal/system"
	"github.com/ArthurV1nicius/captai-server/internal/update"
)

// Barra de versão nova no topo da janela. No Windows e no Linux o botão
// "Atualizar agora" baixa, confere e instala a versão nova e reinicia o
// programa; no macOS (ou sem permissão na pasta) "Ver atualização" abre a
// página da release.

func (u *UI) buildUpdateBar() {
	u.updLabel = widget.NewLabel("")
	u.updLabel.Wrapping = fyne.TextWrapWord
	u.updLabel.Importance = widget.SuccessImportance
	u.updBtn = widget.NewButtonWithIcon("", theme.DownloadIcon(), nil)
	u.updBtn.Importance = widget.HighImportance
	u.updNotes = widget.NewButton("Ver novidades", nil)
	u.updClose = widget.NewButtonWithIcon("", theme.CancelIcon(), func() {
		u.updBox.Hide()
		u.updDismissed = u.updShown // não mostrar de novo a mesma versão a cada hora
	})
	u.updClose.Importance = widget.LowImportance
	u.updProgress = widget.NewProgressBar()
	u.updProgress.Hide()
	u.updBox = container.NewBorder(nil, u.updProgress, widget.NewIcon(theme.InfoIcon()),
		container.NewHBox(u.updBtn, u.updNotes, u.updClose), u.updLabel)
	u.updBox.Hide()
}

// showUpdate mostra a barra "versão nova disponível".
func (u *UI) showUpdate(r app.ReleaseInfo) {
	if u.updating {
		return
	}
	u.updShown = r.Version
	u.updLabel.Importance = widget.SuccessImportance
	u.updLabel.SetText(fmt.Sprintf("Nova versão disponível: v%s (você está usando a v%s).", r.Version, app.Version))
	openPage := func() {
		if link, err := url.Parse(r.URL); err == nil {
			_ = u.fa.OpenURL(link)
		}
	}
	u.updProgress.Hide()
	u.updClose.Enable()
	if update.Supported() {
		u.updBtn.SetText("Atualizar agora")
		u.updBtn.SetIcon(theme.DownloadIcon())
		u.updBtn.OnTapped = func() { u.confirmUpdate(r) }
		u.updNotes.OnTapped = openPage
		u.updNotes.Show()
	} else {
		if update.PackageManaged() {
			u.updLabel.SetText(u.updLabel.Text + " Atualize pelo gerenciador de pacotes do sistema (ex.: paru -Syu).")
		}
		u.updBtn.SetText("Ver atualização")
		u.updBtn.SetIcon(theme.ComputerIcon())
		u.updBtn.OnTapped = openPage
		u.updNotes.Hide()
	}
	u.updBtn.Show()
	u.updBtn.Enable()
	u.updBox.Show()
}

// confirmUpdate avisa, antes de atualizar, que a transmissão vai parar por
// alguns segundos se houver aparelhos conectados.
func (u *UI) confirmUpdate(r app.ReleaseInfo) {
	n := len(u.app.Streams())
	if n == 0 {
		u.startUpdate(r)
		return
	}
	who := "1 aparelho está conectado"
	if n > 1 {
		who = fmt.Sprintf("%d aparelhos estão conectados", n)
	}
	msg := widget.NewLabel(who + ". Para atualizar, o programa reinicia: a transmissão para por " +
		"alguns segundos e os aparelhos reconectam sozinhos.")
	msg.Wrapping = fyne.TextWrapWord
	d := dialog.NewCustomWithoutButtons("Atualizar para a v"+r.Version+"?", msg, u.w)
	cancel := newKeyButton(u.onKey, "Agora não", theme.CancelIcon(), func() { d.Hide() })
	ok := newKeyButton(u.onKey, "Atualizar", theme.DownloadIcon(), func() {
		d.Hide()
		u.startUpdate(r)
	})
	ok.Importance = widget.HighImportance
	d.SetButtons([]fyne.CanvasObject{cancel, ok})
	d.Resize(fyne.NewSize(460, 0))
	pop := u.pushKeys(func(k *fyne.KeyEvent) {
		if k.Name == fyne.KeyEscape {
			d.Hide()
			return
		}
		buttonNav(u.w.Canvas(), k, []*keyButton{cancel, ok}, ok)
	})
	d.SetOnClosed(pop)
	d.Show()
	u.w.Canvas().Focus(ok)
}

// startUpdate baixa, confere e instala a versão nova e fecha o programa
// para o main.go abrir a nova.
func (u *UI) startUpdate(r app.ReleaseInfo) {
	exe, err := system.ExePath()
	if err != nil {
		u.updateError(r, err)
		return
	}
	u.updating = true
	u.updBtn.Disable()
	u.updNotes.Hide()
	u.updClose.Disable()
	u.updProgress.SetValue(0)
	u.updProgress.Show()
	u.updLabel.SetText(fmt.Sprintf("Baixando a v%s…", r.Version))
	u.app.Logf("Atualização: baixando a v%s", r.Version)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		newExe, err := update.Download(ctx, exe, r.Version, r.Assets, func(done, total int64) {
			if total > 0 {
				fyne.Do(func() { u.updProgress.SetValue(float64(done) / float64(total)) })
			}
		})
		if err == nil {
			fyne.Do(func() { u.updLabel.SetText(fmt.Sprintf("Instalando a v%s…", r.Version)) })
			err = update.Install(exe, newExe)
		}
		fyne.Do(func() {
			if err != nil {
				u.updateError(r, err)
				return
			}
			u.app.Logf("Atualização: v%s instalada; reiniciando", r.Version)
			u.updLabel.SetText("Reiniciando…")
			u.restart = Restart{Exe: exe, Version: r.Version}
			u.quit()
		})
	}()
}

func (u *UI) updateError(r app.ReleaseInfo, err error) {
	u.updating = false
	u.app.Logf("Atualização: falhou: %v", err)
	u.showUpdate(r)
	u.updLabel.Importance = widget.DangerImportance
	u.updLabel.SetText(fmt.Sprintf("Não foi possível atualizar para a v%s: %v. "+
		"Tente de novo ou baixe pela página (Ver novidades).", r.Version, err))
}

// afterUpdate roda quando a janela abre: depois de uma atualização, avisa
// que deu certo (e apaga a versão anterior) ou que a nova não abriu.
func (u *UI) afterUpdate() {
	switch {
	case u.updatedFrom != "":
		if exe, err := system.ExePath(); err == nil {
			// espera um pouco: se a janela abriu, a versão nova funciona
			go func() {
				time.Sleep(2 * time.Second)
				update.Confirm(exe)
			}()
		}
		u.app.Logf("Atualizado da v%s para a v%s", u.updatedFrom, app.Version)
		u.showUpdateNote(fmt.Sprintf("Programa atualizado da v%s para a v%s.", u.updatedFrom, app.Version), widget.SuccessImportance)
	case u.updateFailed != "":
		u.app.Logf("A v%s não abriu depois da atualização; o programa voltou para a v%s", u.updateFailed, app.Version)
		u.showUpdateNote(fmt.Sprintf("A v%s não abriu neste computador e o programa voltou para a v%s. "+
			"Baixe a versão nova pela página da release ou conte o problema em Issues no GitHub.",
			u.updateFailed, app.Version), widget.DangerImportance)
	}
}

// showUpdateNote mostra um recado na barra de atualização, só com o X.
func (u *UI) showUpdateNote(text string, imp widget.Importance) {
	u.updLabel.Importance = imp
	u.updLabel.SetText(text)
	u.updBtn.Hide()
	u.updNotes.Hide()
	u.updProgress.Hide()
	u.updClose.Enable()
	u.updBox.Show()
}
