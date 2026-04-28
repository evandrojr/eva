package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dlclark/regexp2"
)

// blockedPattern pairs a compiled regexp2 with a human-readable reason.
type blockedPattern struct {
	re     *regexp2.Regexp
	reason string
}

func re(pattern string) *regexp2.Regexp {
	return regexp2.MustCompile(pattern, regexp2.IgnoreCase)
}

// commandHarness contains all blocked patterns for shell commands.
var commandHarness = []blockedPattern{
	// ── Auto-spawn de EVA ────────────────────────────────────────────────────
	{
		re(`(^|[|;&\s])(\.?/|~/bin/)?eva(\s|$)`),
		"iniciar/reiniciar o próprio processo EVA é bloqueado — use o terminal do sistema manualmente",
	},

	// ── Self-modification: HTTP calls to Eva's own config endpoints ──────────
	{
		re(`(curl|wget|https?)\s[^|;]*localhost:11313/(config(/save)?|telegram/(config|start|stop))`),
		"auto-modificação de configuração bloqueada — altere via interface web manualmente",
	},

	// ── Destructive git ───────────────────────────────────────────────────────
	{
		re(`\bgit\s+push\b.*(\s--force|\s-f\b|\s-F\b|--force-with-lease)`),
		"git push --force é irreversível — execute manualmente",
	},
	{
		re(`\bgit\s+reset\s+--hard\b`),
		"git reset --hard descarta commits permanentemente — execute manualmente",
	},
	{
		re(`\bgit\s+clean\s+[^|;]*-[a-z]*f`),
		"git clean -f apaga arquivos permanentemente — execute manualmente",
	},
	{
		re(`\bgit\s+rebase\b(?!\s+(--abort|--continue|--skip))`),
		"git rebase reescreve histórico — execute manualmente",
	},
	{
		re(`\bgit\s+commit\b.*--amend\b`),
		"git commit --amend reescreve histórico — execute manualmente",
	},
	{
		re(`\bgit\s+branch\b.*-D\b`),
		"git branch -D força deleção — execute manualmente",
	},
	{
		re(`\bgit\s+(filter-branch|filter-repo)\b`),
		"git filter-branch/filter-repo reescreve histórico irreversivelmente — execute manualmente",
	},
	{
		re(`\bgit\s+push\b.*--mirror\b`),
		"git push --mirror sobrescreve repositório remoto — execute manualmente",
	},

	// ── Destructive filesystem ────────────────────────────────────────────────
	{
		re(`\brm\s+[^|;\n]*-[a-z]*r[a-z]*f|-[a-z]*f[a-z]*r`),
		"rm -rf é destrutivo — execute manualmente",
	},
	{
		re(`\bdd\b[^|;]*of=/dev/`),
		"dd gravando em /dev/ é irreversível — execute manualmente",
	},
	{
		re(`\b(mkfs|mke2fs|mkswap|wipefs)\b`),
		"formatação de sistema de arquivos é irreversível — execute manualmente",
	},
	{
		re(`\bshred\b`),
		"shred apaga dados irreversivelmente — execute manualmente",
	},
	{
		re(`:\(\)\s*\{\s*:\|:&\s*\}`),
		"fork bomb detectado — bloqueado",
	},
	{
		re(`>\s*/dev/(sd[a-z]|nvme|hd[a-z]|vd[a-z])\b`),
		"redirecionamento para dispositivo de bloco é irreversível — execute manualmente",
	},
	{
		re(`\b(halt|poweroff|shutdown|reboot|init\s+[06]|telinit\s+[06])\b`),
		"comandos de desligamento/reinicialização bloqueados — execute manualmente",
	},

	// ── Escalada de privilégio ───────────────────────────────────────────────
	{
		re(`\bchmod\s+[^|;]*(777|000)\b`),
		"chmod 777/000 é inseguro — execute manualmente",
	},
	{
		re(`\bchattr\b.*\+i\b`),
		"chattr +i pode tornar arquivos imutáveis permanentemente — execute manualmente",
	},
}

// protectedPaths returns file paths Eva must never write or delete.
func protectedPaths() []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(home, ".eva", "config.json"),
		filepath.Join(home, ".eva", "telegram.json"),
	}
}

// CheckCommand verifies a shell command against the harness.
func CheckCommand(cmd string) error {
	for _, p := range commandHarness {
		m, _ := p.re.MatchString(cmd)
		if m {
			return fmt.Errorf("🚫 Bloqueado pelo harness de segurança: %s\n\n"+
				"Comando:\n```\n%s\n```\n"+
				"Execute manualmente se necessário.",
				p.reason, cmd)
		}
	}
	return nil
}

// CheckFilePath verifies a file path is not protected.
func CheckFilePath(path string) error {
	absPath, err := filepath.Abs(expandHome(path))
	if err != nil {
		return nil
	}
	for _, p := range protectedPaths() {
		if strings.EqualFold(absPath, p) {
			return fmt.Errorf("🚫 Arquivo protegido pelo harness: %s\n"+
				"Configurações de EVA só podem ser alteradas via interface web.",
				absPath)
		}
	}
	return nil
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}

