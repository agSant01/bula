package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/gsantiago/bula/internal/auth"
	"github.com/gsantiago/bula/internal/config"
	bcrypto "github.com/gsantiago/bula/internal/crypto"
	"github.com/gsantiago/bula/internal/host"
	"github.com/gsantiago/bula/internal/qr"
	"github.com/gsantiago/bula/internal/share"
	"github.com/gsantiago/bula/internal/tunnel"
	"github.com/gsantiago/bula/internal/tunnel/cloudflare"
	"github.com/gsantiago/bula/internal/tunnel/ngrok"
)

func shareHelp(mode auth.Mode) string {
	commands := "ls, rm <number>, who, drop <id>, pin, connection, chat, chat <id>, say <id> <text>, help"
	if mode == auth.TokenHandoff {
		commands = "ls, rm <number>, who, drop <id>, connection, chat, chat <id>, say <id> <text>, help"
	}
	return "Type or drop paths here to share more files.\nOther commands: " + commands + ". Ctrl-C stops sharing."
}

func newShareCmd(opts *options) *cobra.Command {
	var localOnly, snapshot bool
	var modeName, tokenFile, provider, iface string
	var port int
	cmd := &cobra.Command{
		Use:   "share [files...]",
		Short: "Share files read-only, and add more while the share is live",
		RunE: func(cmd *cobra.Command, args []string) error {
			paths, cfg, err := loadRuntime(opts)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("mode") {
				modeName = cfg.Mode
			}
			mode, err := shareMode(modeName, tokenFile)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("provider") {
				cfg.Provider = provider
			}
			if cmd.Flags().Changed("port") {
				cfg.Network.Port = port
			}
			if cmd.Flags().Changed("interface") {
				cfg.Network.Interface = iface
			}
			if err := cfg.Validate(); err != nil {
				return namedHostnameProblem(err)
			}
			if err := namedHostnameReady(cfg); err != nil {
				return err
			}
			if err := ngrokReady(cfg); err != nil {
				return err
			}
			if cfg.Provider == config.ProviderP2P {
				localOnly = true
			}
			ctx, stop := signal.NotifyContext(context.Background(), stopSignals...)
			defer stop()
			session, err := host.Start(ctx, host.Options{
				Paths:     paths,
				Config:    cfg,
				Files:     args,
				Snapshot:  snapshot,
				LocalOnly: localOnly,
				Mode:      mode,
			})
			if err != nil {
				return shareProblem(err)
			}
			defer session.Stop()

			if session.Link != "" {
				code, err := qr.Text(session.Link)
				if err != nil {
					return err
				}
				fmt.Println(code)
			}
			if tokenFile != "" {
				if err := writeToken(tokenFile, session.Token); err != nil {
					return err
				}
			}
			printInvite(os.Stdout, session)
			if tokenFile != "" {
				fmt.Printf("The token is also in %s, without the passphrase.\n", tokenFile)
			}
			fmt.Println(shareHelp(session.Mode))
			go runShareInput(session, os.Stdin, os.Stdout)
			<-ctx.Done()
			return nil
		},
	}
	cmd.Flags().StringVar(&modeName, "mode", string(auth.PhoneJoin), "join mode: phone-join (words and PIN) or token-handoff (token and passphrase); both use a QR")
	cmd.Flags().StringVar(&tokenFile, "token-file", "", "also write the token to a new file, for the token and passphrase join mode")
	cmd.Flags().StringVar(&provider, "provider", "", "how people reach it: cloudflare, p2p, wormhole, or ngrok (default from config)")
	cmd.Flags().IntVar(&port, "port", 0, "TCP origin and UDP P2P port, 0 to pick one")
	cmd.Flags().StringVar(&iface, "interface", "", "network interface to bind, when this computer has more than one")
	cmd.Flags().BoolVar(&localOnly, "local", false, "share on this Wi-Fi without cloudflared")
	cmd.Flags().BoolVar(&snapshot, "snapshot", false, "copy files into a private share directory")
	return cmd
}

func shareMode(name, tokenFile string) (auth.Mode, error) {
	mode, err := auth.ParseMode(name)
	if err != nil {
		return "", problem{
			what:    "could not start the share",
			why:     err.Error(),
			fix:     "Use one of the two, for example:",
			example: "bula share --mode token-handoff",
		}
	}
	if tokenFile != "" && mode != auth.TokenHandoff {
		return "", problem{
			what:    "could not start the share",
			why:     "--token-file needs a token, and a Words and PIN share has none",
			fix:     "Leave out --token-file, or switch to the Token and passphrase join mode:",
			example: "bula share --mode token-handoff --token-file " + tokenFile,
		}
	}
	return mode, nil
}

func printInvite(out io.Writer, session *host.Session) {
	line := func(name, value string) { fmt.Fprintf(out, "%-12s%s\n", name+":", value) }
	line("this computer", session.Instance)
	if session.Fingerprint != "" {
		line("identity", session.Fingerprint)
	}
	if session.Reach == host.ReachWormhole && session.Mode != auth.TokenHandoff {
		line("join", "words and PIN")
	} else {
		line("join", session.Mode.Label())
	}
	line("reach", session.Reach.Label())
	if session.Reach == host.ReachWormhole {
		if session.Mode == auth.TokenHandoff {
			line("token", session.Token)
			line("passphrase", session.Passphrase)
			fmt.Fprint(out, "\nPaste the token into the other Bula. Send the passphrase separately. No public address. One peer. Live files.\n")
			return
		}
		line("words", session.Words)
		line("PIN", session.State().PIN)
		fmt.Fprint(out, "\nThe other computer must run Bula. Enter the words and the PIN. No public address. One peer. Live files.\n")
		return
	}
	line("link", session.Link)
	if session.Mode == auth.TokenHandoff {
		line("token", session.Token)
		line("passphrase", session.Passphrase)
		fmt.Fprint(out, "\nScan the QR or send the link. The QR and link carry the token, not the passphrase. Send the passphrase separately.\n")
		return
	}
	line("address", session.Address)
	line("words", session.Words)
	line("PIN", session.State().PIN)
	fmt.Fprint(out, "\nScan the QR and enter the PIN. The QR and link carry the words, not the PIN.\n")
}

// writeToken never replaces a file.
func writeToken(path, token string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = fmt.Fprintln(f, token)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return problem{
			what: "could not write the token file, so the share stopped",
			why:  err.Error(),
			fix:  "Pick a new file name in a folder you can write to, then run the command again.",
		}
	}
	return nil
}

func ngrokReady(cfg config.File) error {
	if cfg.Provider != config.ProviderNgrok {
		return nil
	}
	if _, err := ngrok.Look(cfg.Providers.Ngrok.Binary); err != nil {
		return err
	}
	return nil
}

func namedHostnameReady(cfg config.File) error {
	if cfg.Provider != config.ProviderCloudflare || cfg.Providers.Cloudflare.Mode != "named" {
		return nil
	}
	zone, _ := cloudflare.OriginZone()
	if err := cloudflare.CheckHostname(cfg.Providers.Cloudflare.Hostname, zone); err != nil {
		return namedHostnameProblem(err)
	}
	return nil
}

func namedHostnameProblem(err error) error {
	fix := "Correct the settings, or pass matching flags."
	if errors.Is(err, cloudflare.ErrHostname) || strings.Contains(err.Error(), "hostname") {
		fix = "Use one name under the domain you chose in cloudflared tunnel login, for example share.example.com. Cloudflare's free certificate does not cover nested names like a.b.example.com."
	}
	return problem{
		what: "could not start the share",
		why:  err.Error(),
		fix:  fix,
	}
}

// shareProblem adds what to do next to an error from starting a share.
func shareProblem(err error) error {
	if errors.Is(err, cloudflare.ErrHostname) {
		return namedHostnameProblem(err)
	}
	if errors.Is(err, tunnel.ErrBusy) || errors.Is(err, host.ErrTunnel) {
		return problem{
			what:    "could not start the share",
			why:     err.Error(),
			fix:     "The selected provider did not start. Try again, or pick another provider:",
			example: "bula share --provider p2p",
		}
	}
	if errors.Is(err, ngrok.ErrNotInstalled) {
		return problem{
			what:    "could not start the share",
			why:     err.Error(),
			fix:     "Install ngrok, add it to PATH, and log in with the ngrok CLI. Or pick another provider:",
			example: "bula share --provider cloudflare",
		}
	}
	return problem{
		what:    "could not start the share",
		why:     err.Error(),
		fix:     "Check that each path exists. You can also start with no files and add them later:",
		example: "bula share",
	}
}

func runShareInput(session *host.Session, in io.Reader, out io.Writer) {
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		words := splitPaths(sc.Text())
		if len(words) == 0 {
			continue
		}
		if err := shareInput(session, words, out); err != nil {
			printError(out, err)
		}
	}
}

func shareInput(session *host.Session, words []string, out io.Writer) error {
	switch words[0] {
	case "help":
		fmt.Fprintln(out, shareHelp(session.Mode))
	case "ls":
		for i, f := range session.State().Files {
			fmt.Fprintf(out, "%d  %s\n", i+1, f.Name)
		}
	case "who":
		devices := session.State().Devices
		if len(devices) == 0 {
			fmt.Fprintln(out, "no devices connected")
		}
		for _, d := range devices {
			ago := time.Since(time.Unix(d.Since, 0)).Truncate(time.Second)
			fmt.Fprintf(out, "%s  %s  %s", d.ID, d.Addr, ago)
			if d.Name != "" && d.Name != d.ID {
				fmt.Fprintf(out, "  %s", d.Name)
			}
			if d.Fingerprint != "" {
				fmt.Fprintf(out, "  %s", d.Fingerprint)
			}
			fmt.Fprintln(out)
		}
	case "connection":
		printShareConnection(session, words[1:], out)
	case "drop":
		if len(words) < 2 {
			return problem{
				what:    "could not disconnect a device",
				why:     "drop needs the ID of a connected device",
				fix:     "Type who to list devices, then for example:",
				example: "drop word-word-1234",
			}
		}
		if err := session.DisconnectDevice(words[1]); err != nil {
			return problem{
				what: "could not disconnect that device",
				why:  err.Error(),
				fix:  "Type who to see who is connected.",
			}
		}
	case "chat":
		return printShareChat(session, words[1:], out)
	case "say":
		peer, text, err := sayArgs(session, words[1:])
		if err != nil {
			return err
		}
		if err := session.Say(peer, text); err != nil {
			return problem{
				what:    "could not send that message",
				why:     err.Error(),
				fix:     "Type a device ID from who, then a message, for example:",
				example: "say word-word-1234 the files are on the left",
			}
		}
	case "pin":
		if err := session.NewPIN(); err != nil {
			return problem{
				what:    "could not make a new PIN",
				why:     err.Error(),
				fix:     "Only the Words and PIN join mode uses a PIN. To use it, stop this share and start another:",
				example: "bula share --mode phone-join",
			}
		}
		fmt.Fprintf(out, "PIN: %s\n", session.State().PIN)
	case "rm":
		files := session.State().Files
		n, err := strconv.Atoi(strings.Join(words[1:], " "))
		if err != nil || n < 1 || n > len(files) {
			return problem{
				what:    "could not remove a file",
				why:     "rm needs the number of a file in this share",
				fix:     "Type ls to see the numbers, then for example:",
				example: "rm 1",
			}
		}
		session.Remove(files[n-1].ID)
		fmt.Fprintf(out, "removed %s\n", files[n-1].Name)
	default:
		if err := session.Add(words); err != nil {
			return problem{
				what: "could not add that, so the share did not change",
				why:  err.Error(),
				fix:  "Check the path, or type help to see the commands.",
			}
		}
		fmt.Fprintf(out, "sharing %d files\n", len(session.State().Files))
	}
	return nil
}

func printShareConnection(session *host.Session, words []string, out io.Writer) {
	state := session.State()
	if len(words) == 0 {
		fmt.Fprintln(out, "This share")
		fmt.Fprint(out, bcrypto.FormatConnection(state.Connection))
		if len(state.Devices) == 0 {
			fmt.Fprintln(out, "\nNo devices connected. Type who after someone joins, then connection <id>.")
			return
		}
		fmt.Fprintln(out, "\nConnected devices")
		for _, d := range state.Devices {
			fmt.Fprintf(out, "\n%s\n", d.ID)
			fmt.Fprint(out, bcrypto.FormatConnection(d.Connection))
		}
		return
	}
	for _, d := range state.Devices {
		if d.ID == words[0] {
			fmt.Fprint(out, bcrypto.FormatConnection(d.Connection))
			return
		}
	}
	fmt.Fprintf(out, "no connected device %s. Type who to list devices.\n", words[0])
}

func printShareChat(session *host.Session, words []string, out io.Writer) error {
	inbox := session.Chat()
	if len(words) > 0 {
		peer := words[0]
		for _, thread := range inbox.Threads {
			if thread.Peer == peer {
				printThread(out, thread)
				return nil
			}
		}
		fmt.Fprintf(out, "no messages yet with %s\n", peer)
		return nil
	}
	if len(inbox.Threads) == 0 {
		fmt.Fprintln(out, "no messages yet")
		return nil
	}
	for _, thread := range inbox.Threads {
		last := ""
		if n := len(thread.Msgs); n > 0 {
			last = thread.Msgs[n-1].Text
		}
		fmt.Fprintf(out, "%s  %s\n", thread.Peer, last)
	}
	fmt.Fprintln(out, "Type chat <id> to read a thread.")
	return nil
}

func printThread(out io.Writer, log share.ChatLog) {
	if len(log.Msgs) == 0 {
		fmt.Fprintln(out, "no messages yet")
		return
	}
	for _, msg := range log.Msgs {
		who := "them"
		if msg.Kind == "you" {
			who = "you"
		} else if msg.From != "" {
			who = msg.From
		}
		fmt.Fprintf(out, "%s  %s\n", who, msg.Text)
	}
}

func sayArgs(session *host.Session, words []string) (peer, text string, err error) {
	devices := session.State().Devices
	if len(words) > 0 && knownPeer(session, words[0]) {
		peer = words[0]
		text = strings.TrimSpace(strings.Join(words[1:], " "))
		if text == "" {
			return "", "", sayProblem("type a message after the device ID", "say "+peer+" the files are on the left")
		}
		return peer, text, nil
	}
	text = strings.TrimSpace(strings.Join(words, " "))
	if len(devices) == 1 {
		if text == "" {
			return "", "", sayProblem("type a message first", "say the files are on the left")
		}
		return devices[0].ID, text, nil
	}
	if len(devices) == 0 {
		return "", "", sayProblem("nobody is connected", "Wait until who lists a device, then: say word-word-1234 hello")
	}
	return "", "", problem{
		what:    "could not send that message",
		why:     "more than one device is connected, so say needs a device ID",
		fix:     "Type who, then for example:",
		example: "say " + devices[0].ID + " the files are on the left",
	}
}

func knownPeer(session *host.Session, id string) bool {
	for _, d := range session.State().Devices {
		if d.ID == id {
			return true
		}
	}
	for _, thread := range session.Chat().Threads {
		if thread.Peer == id {
			return true
		}
	}
	return false
}

func sayProblem(why, example string) problem {
	return problem{
		what:    "could not send that message",
		why:     why,
		fix:     "Type a device ID from who, then a message, for example:",
		example: example,
	}
}

// splitPaths splits a line like a shell does, because a terminal escapes or
// quotes the paths of files dropped on it.
func splitPaths(line string) []string {
	var out []string
	var word strings.Builder
	var quote rune
	started, escaped := false, false
	for _, r := range line {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			started, escaped = true, true
		case r == quote:
			quote = 0
		case quote == 0 && (r == '\'' || r == '"'):
			started, quote = true, r
		case quote == 0 && (r == ' ' || r == '\t'):
			if started {
				out = append(out, word.String())
				word.Reset()
				started = false
			}
		default:
			started = true
			word.WriteRune(r)
		}
	}
	if started {
		out = append(out, word.String())
	}
	return out
}
