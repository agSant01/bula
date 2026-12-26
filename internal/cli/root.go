package cli

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/gsantiago/bulla/internal/config"
	bcrypto "github.com/gsantiago/bulla/internal/crypto"
)

type options struct {
	home string
}

// Run executes the CLI and returns a process exit code.
func Run(args []string) int {
	if err := bcrypto.RequireFIPS(); err != nil {
		printError(os.Stderr, err)
		return 1
	}
	if len(args) == 0 && openUIByDefault() {
		args = []string{"ui"}
	}
	cmd := newRoot()
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		printError(os.Stderr, err)
		return 1
	}
	return 0
}

func openUIByDefault() bool {
	if inAppBundle() {
		return true
	}
	return runtime.GOOS == "windows"
}

// inAppBundle reports whether this is Bula.app, which macOS starts without
// arguments.
func inAppBundle() bool {
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/")
}

func newRoot() *cobra.Command {
	opts := &options{}
	root := &cobra.Command{
		Use:           "bula",
		Short:         "Read-only file share with P2P and browser download",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		RunE:          runGroup,
	}
	root.SetFlagErrorFunc(flagProblem)
	root.PersistentFlags().StringVar(&opts.home, "home", "", "override home directory, for example ~/.bulla")
	root.AddCommand(newShareCmd(opts), newReceiveCmd(opts), newUICmd(opts), newDoctorCmd(opts), newTunnelCmd(opts), newCompletionCmd(root))
	return root
}

func loadRuntime(opts *options) (config.Paths, config.File, error) {
	paths, cfg, err := readRuntime(opts)
	if err != nil {
		err = problem{
			what: "could not load Bulla's settings",
			why:  err.Error(),
			fix:  "Correct the file or folder named above, then run the command again.",
		}
	}
	return paths, cfg, err
}

func readRuntime(opts *options) (config.Paths, config.File, error) {
	paths, err := config.Resolve(opts.home)
	if err != nil {
		return config.Paths{}, config.File{}, err
	}
	if err := paths.Ensure(); err != nil {
		return config.Paths{}, config.File{}, err
	}
	cfg, err := config.Load(paths)
	if err != nil {
		return config.Paths{}, config.File{}, err
	}
	return paths, cfg, nil
}

func newCompletionCmd(root *cobra.Command) *cobra.Command {
	return &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completions",
		Args:  completionArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			switch args[0] {
			case "bash":
				return root.GenBashCompletion(os.Stdout)
			case "zsh":
				return root.GenZshCompletion(os.Stdout)
			case "powershell":
				return root.GenPowerShellCompletion(os.Stdout)
			default:
				return root.GenFishCompletion(os.Stdout, true)
			}
		},
	}
}

func completionArgs(_ *cobra.Command, args []string) error {
	p := problem{
		what:    "could not make shell completions",
		fix:     "Name one shell: bash, zsh, fish, or powershell.",
		example: "bula completion zsh",
	}
	switch {
	case len(args) == 0:
		p.why = "no shell was given"
	case len(args) > 1:
		p.why = fmt.Sprintf("it takes one shell, but got %d", len(args))
	case !slices.Contains([]string{"bash", "zsh", "fish", "powershell"}, args[0]):
		p.why = fmt.Sprintf("%q is not a shell Bulla supports", args[0])
	default:
		return nil
	}
	return p
}
