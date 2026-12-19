# Rigwatch

Monitor CPU, GPU, RAM, and disk usage on your remote servers with a live-updating terminal dashboard.

## Installation

**Quick install (Linux/macOS):**
```bash
curl -fsSL https://raw.githubusercontent.com/allisonhere/rigwatch/master/install.sh | sh
```

This auto-detects your OS/architecture, downloads the latest release binary, and installs it to your PATH. Override the install location with `RIGWATCH_INSTALL=~/bin` or pin a version with `RIGWATCH_VERSION=v0.0.10`.

### Pre-built Binaries

Prefer to grab a binary yourself? Download it for your platform from the [Releases page](https://github.com/allisonhere/rigwatch/releases).

**Supported platforms:**
- `rigwatch-linux-amd64`, `rigwatch-linux-arm64`
- `rigwatch-darwin-amd64` (Intel Mac), `rigwatch-darwin-arm64` (Apple Silicon)
- `rigwatch-windows-amd64.exe`, `rigwatch-windows-arm64.exe`

### From Source

#### AUR
```bash
yay -S rigwatch-git
```

#### Manual

```bash
git clone https://github.com/allisonhere/rigwatch.git
cd rigwatch
make install
```

This will install to `~/.local/bin`. Make sure this directory is in your PATH (it usually is):

```bash
export PATH="$HOME/.local/bin:$PATH"
```

### Prerequisites

- Go 1.21 or higher
- SSH access to remote hosts
- SSH keys loaded in your SSH agent

## Usage

Simply run:

```bash
rigwatch
```

The tool will:
1. Scan your `~/.ssh/config` for available hosts
2. Present an interactive list to select from
3. Connect and display a live dashboard
4. Update stats every 5 seconds (configurable)

**Multi-host workflow:**
- Start by selecting one or more hosts (use `Space` to toggle selection)
- Press `Enter` to connect and view the dashboard
- While in the dashboard, press `c` to return to host selection to add/remove hosts
- Press `n` to cycle through connected hosts (like tmux sessions)
- Press `t` to toggle overview mode, showing all selected hosts at once with GPU pressure summaries
- Press `g` to open the quad view, with up to four large host panes per page
- In quad view, press `Tab` / `Shift+Tab` to focus a pane and `[` / `]` to cycle that host's theme
- Press `s` to exit the dashboard and drop into an interactive SSH shell with the current host
- All connections remain active - no need to reconnect! A host that stops answering is marked `OFFLINE` on its tile, its last readings are dimmed, and rigwatch redials it on every refresh until it is back.

### Configuration

**Update Interval:**

Control how often the dashboard refreshes in seconds (default: 5). Supports decimal values for sub-second updates:

```bash
# Update every second
rigwatch -n 1

# Update 10 times per second (100ms)
rigwatch -n 0.1

# or with an env var
export SSH_DASHBOARD_INTERVAL=0.5
rigwatch
```

**Keybindings:**
- `q` or `Ctrl+C` - Quit
- `Space` - Select/deselect hosts (in host selection screen)
- `Enter` - Connect to selected host(s)
- `n` - Switch to next host (when multiple hosts selected)
- `t` - Toggle overview screen (shows all hosts at once)
- `g` - Toggle quad grid view
- `Tab` / `Shift+Tab` - Focus next/previous quad pane
- `[` / `]` - Cycle the focused host's theme in quad view
- `s` - Exit and SSH into current host
- `c` - Add hosts (from dashboard, returns to host selection)
- `v` - Display-mode picker (single, dual, grid, overview)
- `y` - Cycle the style (`aurora`, `classic`, `drift`)
- `e` - Event timeline
- `z` - Calm mode
- `/` - Filter the host list
- `?` - Help

**Reading the dashboard:**

Color is tied to your configured thresholds, not to decoration:

- **Bar color encodes the value, not the bar's length.** A bar is green while the metric is below its warn level, amber past warn, and red past crit — so a long-but-nominal bar stays green and a short critical one still reads red.
- **Panel borders carry severity.** A panel with a metric past warn turns amber and is marked `▲`; past crit it turns red, is marked `■`, and pulses. Everything else stays in the theme's border color, so the one panel worth looking at is the one that stands out.
- **Trends are braille graphs**, packing two samples per character. In the `aurora` style they are area graphs colored by height: each cell takes the color of the level it sits at, so a spike is green at its foot and amber or red where it crossed warn or crit, and stays that way after the metric recovers. The single-host view grows them with the terminal (up to six rows); the grid keeps them to one row. In `classic` and `drift` they are sparklines whose warn/crit points are colored at the moment they happened.
- **Gauges show the distance to trouble.** In `aurora` the warn and crit levels are notched into each gauge's empty track in their own colors.
- **Each tile leads with its worst reading rendered large**, so a wall of panes is scannable without reading the small type. In `aurora` the single-host view leads with a strip of dials instead (CPU, GPU, VRAM, RAM, hottest sensor, fullest disk, swap); each dial's arc is the same green-to-red scale, lit up to the reading.
- **The header wave follows load.** In `aurora` it is a ripple while the selected hosts are idle and a swell when their CPUs are busy.

Thresholds are configurable per metric from the settings screen (`o` from the host list); leave a pair blank to switch that metric's alerts off. Gradients, background fills and the critical pulse require a truecolor terminal and degrade automatically on 256-color terminals.

**Styles and themes:**

A style decides how things are drawn; a theme decides their colors. Any theme works under any style.

- **Styles** — `aurora` (the default: gradient frames, dials, area graphs, a mirrored network graph, a per-core equalizer), `classic` (boxed neon panels) and `drift` (flat sections, thin gauges). Press `y` on any dashboard screen to cycle them, or pick one in Settings. Each style brings its own palette along (`borealis`, `rigwatch`, `mar`) unless you have chosen a different theme yourself.
- **Themes** — the default is `borealis`; `rigwatch` is the original palette. Set the default in Settings. Themes are also per host: in quad view, focus a pane with `Tab` and cycle that host's theme with `[` / `]`. Choices are saved to your user config directory at `rigwatch/themes.json` and follow the SSH host alias across solo, overview, and quad views.

## Insights, timeline and calm mode

- **GPU processes** — the single-host view lists which processes hold VRAM and how busy they keep the GPU (NVIDIA via `nvidia-smi pmon`, AMD via the kernel's DRM `fdinfo`). Over SSH you only see processes your user may inspect.
- **Throttle detection** — the GPU panel shows the current clock against its maximum, and the INSIGHTS panel calls out thermal or power throttling (NVIDIA reports the real reason; AMD and the CPU are inferred only when clocks are far down under load *and* the card is at its power cap or near its critical temperature).
- **Forecasts** — RAM growth and filling disks are fitted over the last 30 minutes and reported as "full in ~3h" once there is at least 10 minutes of a clearly linear trend. History is kept in memory for the session.
- **Event timeline** (`e`) — alerts, recoveries, throttling, forecasts and outages are logged to `~/.config/rigwatch/events.jsonl` (capped) and shown newest first; `f` filters by host.
- **Calm mode** (`z`, or Settings) — dims every host with no active alert, so a problem is the only thing on screen at full color.

## SSH Configuration

Make sure your `~/.ssh/config` is properly configured:

```
Host myserver
    HostName 192.168.1.100
    User username
    Port 22  # optional
    IdentityFile ~/.ssh/id_rsa  # optional

Host gpu-server
    HostName gpu.example.com
    User admin
    IdentityFile ~/.ssh/id_ed25519  # optional
```

### SSH Agent

The dashboard uses SSH agent for authentication. Make sure your keys are loaded:

```bash
ssh-add ~/.ssh/id_rsa
ssh-add ~/.ssh/id_ed25519

# verify
ssh-add -l
```

## Remote Requirements

The remote hosts should have these commands available:
- `lscpu` - CPU information
- `top` - CPU usage
- `free` - RAM information
- `df` - Disk usage
- `nvidia-smi` - GPU information (NVIDIA GPUs only)
- `amd-smi` or `rocm-smi` - GPU information (AMD GPUs only)

Most Linux distributions include these by default.

## Development

### Build

```bash
make build
```

### Run

```bash
make run
```

### Releasing

Releases go through the same console as the other Tide apps:

```bash
./deploy.sh            # interactive: bump, build check, tag, GitHub release, AUR
./deploy.sh --check    # readiness checklist only
./deploy.sh --dry-run  # rehearse without committing, tagging or pushing
```

Pushing a `v*` tag runs `.github/workflows/release.yml`, which publishes `rigwatch-<os>-<arch>.tar.gz` assets (for the AUR `rigwatch-bin` package), the bare `rigwatch-<os>-<arch>` binaries that `install.sh` downloads, and `checksums.txt`. `deploy.sh` is shared across the Tide repositories; app details live in `deploy.conf`.

### Build for Multiple Platforms

**Build all platforms with Make:**
```bash
make build-all
```

This creates binaries for:
- Linux (amd64, arm64)
- macOS (amd64, arm64)
- Windows (amd64, arm64)

### Clean

```bash
make clean
```

## License

MIT License - see LICENSE file for details.

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## Troubleshooting

### Connection Issues
- Verify your SSH config is correct
- Test manual connection: `ssh hostname`
- Ensure SSH keys are loaded: `ssh-add -l`

### Missing GPU Information
- (NVIDIA) Verify NVIDIA drivers are installed: `ssh hostname nvidia-smi`
- (AMD) Verify AMD drivers are installed: `ssh hostname amd-smi` or `ssh hostname rocm-smi`

### Permission Denied
- Check SSH key permissions (should be 600)
- Verify the user has appropriate access rights

## Acknowledgments

Rigwatch began from the `ssh-dashboard` codebase and has since grown into a substantially expanded continuation with managed hosts, key installation, multi-host pane layouts, per-host themes, broader telemetry, and release tooling. Credit is due to the original ssh-dashboard work and the contributors visible in the project history: AlpinDale, Leon Letto, bitwise, and Allie Bayless.

Built with:
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) - TUI framework
- [Lipgloss](https://github.com/charmbracelet/lipgloss) - Terminal styling
- [Bubbles](https://github.com/charmbracelet/bubbles) - TUI components
