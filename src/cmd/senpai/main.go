package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"git.sr.ht/~delthas/senpai/src"
)

func main() {
	var configPath string
	var nickname string
	var debug bool
	var version bool
	flag.StringVar(&configPath, "config", "", "path to the configuration file")
	flag.StringVar(&nickname, "nickname", "", "nick name/display name to use")
	flag.BoolVar(&debug, "debug", false, "show raw protocol data in the home buffer")
	flag.BoolVar(&version, "version", false, "show version info")
	flag.Parse()

	if version {
		if v, ok := senpai.BuildVersion(); ok {
			fmt.Printf("senpai version %v\n", v)
		} else {
			fmt.Printf("senpai (unknown version)\n")
		}
		return
	}

	socketDir := os.Getenv("XDG_RUNTIME_DIR")
	if socketDir == "" {
		socketDir = os.TempDir()
	}
	socketDir = filepath.Join(socketDir, "senpai")

	var link string
	if _, err := url.Parse(flag.Arg(0)); err == nil {
		link = flag.Arg(0)
	}
	if link != "" {
		ok, err := sendOpenLink(socketDir, link)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to send open link to another instance: %v\n", err)
		} else if ok {
			// Sent link open command to another instance, exit.
			return
		}
	}

	var previousConfigPath string
	if configPath == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			panic(err)
		}
		if runtime.GOOS == "darwin" {
			if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" && dir != configDir {
				previousConfigPath = configDir
				configDir = dir
			}
		}
		configPath = path.Join(configDir, "senpai", "senpai.scfg")
		if previousConfigPath != "" {
			previousConfigPath = path.Join(previousConfigPath, "senpai", "senpai.scfg")
		}
	}

	input := bufio.NewScanner(os.Stdin)
	cfg, err := senpai.LoadConfigFile(configPath)
	if err != nil && errors.Is(err, os.ErrNotExist) && previousConfigPath != "" {
		var ee error
		cfg, ee = senpai.LoadConfigFile(previousConfigPath)
		if ee == nil {
			err = nil
			fmt.Fprintf(os.Stderr, "Configuration assistant: Previous configuration file found at %q; the new default configuration location is now %q\n", previousConfigPath, configPath)
			fmt.Fprintf(os.Stderr, "Configuration assistant: You can run senpai with an explicit -config path argument, or move the file to its new location.\n")
			fmt.Fprintf(os.Stderr, "Configuration assistant: Would you like senpai to move the configuration file to the new location? (examples: yes, no) [optional, default: yes]: ")
			move := true
			scanBool(input, &move)
			if move {
				if err := copyContents(configPath, previousConfigPath); err != nil {
					fmt.Fprintf(os.Stderr, "failed to move the configuration file: %v\n", err)
					os.Exit(1)
					return
				}
				if err := os.Remove(previousConfigPath); err != nil {
					fmt.Fprintf(os.Stderr, "failed to delete the previous configuration file at %q: %v\n", previousConfigPath, err)
					os.Exit(1)
					return
				}
			}
		}
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "failed to load the required configuration file at %q: %s\n", configPath, err)
			os.Exit(1)
			return
		}
		var host, port string
		tls := true
		var nick, password string
		fmt.Fprintf(os.Stderr, "The configuration file at %q was not found.\n", configPath)
		fmt.Fprintf(os.Stderr, "Configuration assistant: senpai will create a configuration file for you.\n\n")
		fmt.Fprintf(os.Stderr, "Important senpai information:\n")
		fmt.Fprintf(os.Stderr, "* senpai is able to connect to at most 1 server at a time.\n")
		fmt.Fprintf(os.Stderr, "* In order to connect to multiple networks, keep message history, search through your messages, and upload files, use an \x1B[1mIRC bouncer\x1B[0m and point senpai to the bouncer.\n")
		fmt.Fprintf(os.Stderr, "* Most senpai users use senpai with the IRC bouncer software \x1B[1msoju\x1B[0m.\n")
		fmt.Fprintf(os.Stderr, "** You can self-host \x1B[1msoju\x1B[0m yourself (it is free and open-source): https://soju.im/\n")
		fmt.Fprintf(os.Stderr, "** You can also use a commercial hosted bouncer (uses \x1B[1msoju\x1B[0m underneath), endorsed by senpai: \x1B[1;4mhttps://irctoday.com/\x1B[0m\n\n")
		fmt.Fprintf(os.Stderr, "Feel free to connect to your server now and configure a bouncer later to enable additional features.\n\n")
		fmt.Fprintf(os.Stderr, "Configuration assistant: Enter your server host (examples: irc.libera.chat, irctoday.com): ")
		for host == "" && input.Scan() {
			host = strings.TrimSpace(input.Text())
		}
		if host == "" {
			fmt.Fprintln(os.Stderr, "Configuration assistant: a server host is required.")
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Configuration assistant: Enter your server port (examples: 6667, 6697) [optional]: ")
		if input.Scan() {
			port = strings.TrimSpace(input.Text())
		}
		fmt.Fprintf(os.Stderr, "Configuration assistant: Enter whether your server uses TLS (examples: yes, no) [optional, default: yes]: ")
		scanBool(input, &tls)
		var defaultNick string
		if u, err := user.Current(); err == nil {
			defaultNick = u.Username
			if _, name, ok := strings.Cut(defaultNick, "\\"); ok {
				defaultNick = name
			}
			fmt.Fprintf(os.Stderr, "Configuration assistant: Enter your nickname [optional, default: %v]: ", defaultNick)
		} else {
			fmt.Fprintf(os.Stderr, "Configuration assistant: Enter your nickname: ")
		}
		for input.Scan() {
			nick = strings.TrimSpace(input.Text())
			if nick != "" || defaultNick != "" {
				break
			}
		}
		if nick == "" {
			nick = defaultNick
		}
		fmt.Fprintf(os.Stderr, "Configuration assistant: Enter your password (only enter if you already have an account) [optional]: ")
		if nick == "" {
			fmt.Fprintln(os.Stderr, "Configuration assistant: a nickname is required.")
			os.Exit(1)
		}
		if input.Scan() {
			password = strings.TrimSpace(input.Text())
		}
		if err := input.Err(); err != nil {
			fmt.Fprintf(os.Stderr, "failed to read configuration input: %v\n", err)
			os.Exit(1)
		}

		folderPath := path.Dir(configPath)
		if err := os.MkdirAll(folderPath, 0700); err != nil {
			fmt.Fprintf(os.Stderr, "failed to create the configuration file folder at %q: %s\n", folderPath, err)
			os.Exit(1)
			return
		}
		var addr string
		if !tls {
			addr += "irc+insecure://"
		}
		addr += host
		if port != "" {
			addr += ":" + port
		}
		content := fmt.Sprintf("address %q\nnickname %q\n", addr, nick)
		if password != "" {
			content += fmt.Sprintf("password %q\n", password)
		}
		if err := os.WriteFile(configPath, []byte(content), 0600); err != nil {
			fmt.Fprintf(os.Stderr, "failed to write the configuration file at %q: %v\n", configPath, err)
			os.Exit(1)
		}

		cfg, err = senpai.LoadConfigFile(configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to load the configuration file at %q: %s\n", configPath, err)
			os.Exit(1)
			return
		}

		fmt.Fprintf(os.Stderr, "Configuration assistant: Configuration saved to %q. Now starting.", configPath)
		for i := 0; i < 6; i++ {
			time.Sleep(500 * time.Millisecond)
			fmt.Fprintf(os.Stderr, ".")
		}
		fmt.Fprintf(os.Stderr, "\n")
	}

	cfg.OpenLink = link
	cfg.Debug = cfg.Debug || debug
	if nickname != "" {
		cfg.Nick = nickname
	}

	app, err := senpai.NewApp(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to run: %s\n", err)
		os.Exit(1)
		return
	}

	cfgHash := configPathHash(configPath)
	if !cfg.Transient {
		app.RestoreBuffers(getBuffers(cfgHash))
		lastNetID, lastBuffer := getLastBuffer(cfgHash)
		app.SwitchToBuffer(lastNetID, lastBuffer)
		app.SetLastClose(getLastStamp(cfgHash))
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stopSignals()
	stopClose := context.AfterFunc(ctx, app.Close)
	defer stopClose()

	if cfg.LocalIntegrations {
		socketPath := filepath.Join(socketDir, fmt.Sprintf("%v.sock", os.Getpid()))
		listener, err := listenVarlink(socketPath, app)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to start varlink listener: %v\n", err)
		} else {
			defer func() {
				if err := listener.Close(); err != nil {
					fmt.Fprintf(os.Stderr, "failed to close varlink listener: %v\n", err)
				}
			}()
		}
	}

	app.Run()
	app.Close()
	if !cfg.Transient {
		writeBuffers(app.BufferStates(), cfgHash)
		writeLastBuffer(app, cfgHash)
		writeLastStamp(app, cfgHash)
	}
}
