package cli

import (
	_ "embed"
	"io"

	"github.com/spf13/cobra"
)

// skill is an Agent Skill that tells an agent to learn Koll from koll --help
// before it acts. It is embedded here rather than served, because an agent
// needs it before koll knows of any server.
//
//go:embed skill/SKILL.md
var skill string

// Skill is the SKILL.md that koll skill prints.
func Skill() string { return skill }

func (a *app) skillCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "skill",
		Short: "Print an agent skill that teaches an AI agent to work in Koll",
		Long: `Print an agent skill (a SKILL.md, in the format Claude Code and other
agents load skills from) that tells an AI agent when to use koll and to
learn it from koll --help before it acts. It is the same for every server,
so it needs none.

Install it where your agent finds skills, for example for Claude Code:

  mkdir -p ~/.claude/skills/koll
  koll skill > ~/.claude/skills/koll/SKILL.md

Run it again after upgrading koll.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := io.WriteString(a.env.Stdout, skill)
			return err
		},
	}
}
