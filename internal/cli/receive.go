package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/gsantiago/bula/internal/auth"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/receive"
	"github.com/gsantiago/bula/internal/wormhole"
)

const retryAfter = 3 * time.Second

func newReceiveCmd(opts *options) *cobra.Command {
	var outDir string
	var typed secrets
	var follow bool
	cmd := &cobra.Command{
		Use:   "receive [address, link, token, or token file]",
		Short: "Download a share from another Bula",
		Long:  "Download a share from another Bula. It asks for the rest of what the sender sees: the words and the PIN, or the passphrase that goes with a token.",
		Args:  receiveArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, _, err := loadRuntime(opts)
			if err != nil {
				return err
			}
			text := ""
			if len(args) > 0 {
				text = args[0]
				if token, ok := receive.ReadTokenFile(text); ok {
					text = token
				}
			}
			login, err := typed.login(receive.ParsePlace(text), bufio.NewReader(os.Stdin))
			if err != nil {
				return receiveProblem(err)
			}
			ctx, stop := signal.NotifyContext(context.Background(), stopSignals...)
			defer stop()
			client, err := receive.Connect(ctx, paths, login)
			if err != nil {
				return receiveProblem(err)
			}
			defer client.Close()
			hop := client.Connection()
			if client.Direct() {
				if hop.CNSA {
					fmt.Printf("connected directly over TLS 1.3 (CNSA-shaped) as %s\n", client.Device())
				} else if hop.QUICInitialAES128 {
					fmt.Printf("connected directly over QUIC as %s (Initial is AES-128, not CNSA 2.0)\n", client.Device())
				} else {
					fmt.Printf("connected directly as %s\n", client.Device())
				}
			} else if text == "" {
				fmt.Printf("connected through Magic Wormhole as %s\n", client.Device())
			} else {
				fmt.Printf("connected through the web address as %s\n", client.Device())
			}
			fmt.Print(bcrypto.FormatConnection(hop))
			info := client.Info()
			if info.HostFingerprint != "" {
				name := info.HostName
				if name == "" {
					name = info.Host
				}
				fmt.Printf("sender identity: %s %s\n", name, info.HostFingerprint)
			} else if info.Host != "" {
				fmt.Printf("sender: %s\n", info.Host)
			}
			if follow {
				go printChat(ctx, client)
				go receiveChatInput(ctx, client, os.Stdin, os.Stdout)
			}
			err = download(ctx, client, outDir, follow)
			if err == nil || (follow && ctx.Err() != nil) {
				return nil
			}
			return receiveProblem(err)
		},
	}
	cmd.Flags().StringVar(&outDir, "out", ".", "output directory")
	cmd.Flags().StringVar(&typed.words, "words", "", "the words, instead of being asked")
	cmd.Flags().StringVar(&typed.pin, "pin", "", "the PIN, instead of being asked")
	cmd.Flags().StringVar(&typed.passphrase, "passphrase", "", "the passphrase of a token, instead of being asked")
	cmd.Flags().BoolVar(&follow, "follow", false, "stay connected, download files as they are added, and chat")
	return cmd
}

func printChat(ctx context.Context, client *receive.Client) {
	var after uint64
	for {
		log, err := client.WaitChat(ctx, after)
		if err != nil {
			return
		}
		for _, msg := range log.Msgs {
			if msg.ID <= after {
				continue
			}
			who := "someone"
			switch msg.Kind {
			case "you":
				who = "you"
			case "host":
				who = "sender"
			}
			fmt.Printf("chat %s: %s\n", who, msg.Text)
		}
		after = log.Rev
	}
}

func receiveChatInput(ctx context.Context, client *receive.Client, in io.Reader, out io.Writer) {
	fmt.Fprintln(out, "Type say <message> to chat. Ctrl-C stops.")
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		text, ok := strings.CutPrefix(line, "say")
		if !ok {
			fmt.Fprintln(out, "Type say <message> to chat.")
			continue
		}
		if err := client.Say(ctx, strings.TrimSpace(text)); err != nil {
			printError(out, err)
		}
	}
}

// secrets is what people type to join. Empty ones are asked for.
type secrets struct {
	words, pin, passphrase string
}

func (s secrets) login(place receive.Place, in *bufio.Reader) (receive.Login, error) {
	if place.HasToken() {
		if err := ask(in, "passphrase", &s.passphrase, `bula.token --passphrase "three groups of five"`); err != nil {
			return receive.Login{}, err
		}
		return place.TokenLogin(s.passphrase)
	}
	const example = `example-name.trycloudflare.com --words "six words in order" --pin 123456`
	if !place.HasWords() {
		if err := ask(in, "words", &s.words, example); err != nil {
			return receive.Login{}, err
		}
	}
	if err := ask(in, "PIN", &s.pin, example); err != nil {
		return receive.Login{}, err
	}
	return place.PhoneLogin(s.words, s.pin)
}

func receiveArgs(cmd *cobra.Command, args []string) error {
	switch len(args) {
	case 0:
		if cmd.Flags().Changed("words") {
			return nil
		}
		return problem{
			what:    "could not receive files",
			why:     "no sender address was given",
			fix:     "Add the address, link, token, or token file from the sender. For Magic Wormhole, pass the words instead:",
			example: `bula receive --words "six words in order" --pin 123456`,
		}
	case 1:
		return nil
	default:
		return problem{
			what:    "could not receive files",
			why:     fmt.Sprintf("it takes one address or token, but got %d values", len(args)),
			fix:     "Give only the address or the token. Bula then asks you for the rest.",
			example: "bula receive " + args[0],
		}
	}
}

// receiveProblem adds what to do next to an error from a share.
func receiveProblem(err error) error {
	if p := (problem{}); errors.As(err, &p) {
		return p
	}
	p := problem{what: "could not receive files", why: err.Error()}
	switch {
	case errors.Is(err, auth.ErrLocked):
		p.why = "too many wrong PINs were entered, so the share is locked"
		p.fix = `Ask the sender for a new PIN. They choose "Make a new PIN" in the window, or type pin where bula share runs.`
	case errors.Is(err, auth.ErrPIN):
		p.fix = "Check the six digits with the sender, then run the command again."
	case errors.Is(err, auth.ErrWords):
		p.fix = "Check the words and their order with the sender. A new share always has new words."
	case errors.Is(err, auth.ErrToken):
		p.fix = "Check the passphrase with the sender. A new share always has a new token and a new passphrase."
	case errors.Is(err, receive.ErrNeedsToken):
		p.fix = "Ask the sender for the token, or for a file that holds it, then for example:"
		p.example = "bula receive bula.token"
	case errors.Is(err, receive.ErrUnreachable):
		p.fix = "Check the address, and that the sender is still sharing. An address with numbers only works on the sender's network."
	case errors.Is(err, wormhole.ErrOnePeer):
		p.fix = "This Wormhole reach is one other Bula only. Start a new share to pair again."
	case errors.Is(err, wormhole.ErrHelperWait):
		p.fix = "Wait for the sender, or use this Wi-Fi, cloudflared, or ngrok. This Wormhole reach is one other Bula only."
	case errors.Is(err, receive.ErrSignedOut):
		p.why = "the share signed this computer off"
		p.fix = "Run the command again to sign in again."
	default:
		p.fix = "Compare what you entered with what the sender's Bula shows, then run the command again."
	}
	return p
}

// ask fills value from in, unless an option already did.
func ask(in *bufio.Reader, name string, value *string, example string) error {
	if *value != "" {
		return nil
	}
	fmt.Fprint(os.Stderr, name+": ")
	line, err := in.ReadString('\n')
	*value = strings.TrimSpace(line)
	if *value != "" {
		return nil
	}
	if err != nil {
		fmt.Fprintln(os.Stderr)
	}
	return problem{
		what:    "could not receive files",
		why:     "nothing was entered for " + name,
		fix:     "Run the command again and enter it, or pass it as an option:",
		example: "bula receive " + example,
	}
}

// download saves every file once. With follow it goes on until ctx ends.
func download(ctx context.Context, client *receive.Client, outDir string, follow bool) error {
	saved := make(map[string]bool)
	var rev uint64
	for {
		list, err := client.Wait(ctx, rev)
		if err != nil {
			if !follow || ctx.Err() != nil || errors.Is(err, receive.ErrSignedOut) {
				return err
			}
			fmt.Fprintf(os.Stderr, "connection lost, trying again: %v\n", err)
			select {
			case <-ctx.Done():
			case <-time.After(retryAfter):
			}
			continue
		}
		rev = list.Rev
		var failed error
		for _, file := range list.Files {
			if saved[file.ID] {
				continue
			}
			name, err := client.Save(ctx, file, outDir, func(int) {})
			if err != nil {
				failed = errors.Join(failed, fmt.Errorf("%s: %w", file.Name, err))
				continue
			}
			saved[file.ID] = true
			fmt.Printf("saved %s\n", name)
		}
		if !follow {
			return failed
		}
		if failed != nil {
			printError(os.Stderr, receiveProblem(failed))
		}
	}
}
