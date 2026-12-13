package lambdaweb

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/blackbirdworks/gopherstack/pkgs/container"
	"github.com/blackbirdworks/gopherstack/pkgs/portalloc"
)

const (
	appPort          = "8080"
	taskRoot         = "/var/task"
	defaultEntry     = "index.js"
	entrypointEnvVar = "AWS_LAMBDA_NODEJS_ENTRYPOINT"
	listenTimeout    = 10 * time.Second
	listenTick       = 100 * time.Millisecond
	probeReadWindow  = 150 * time.Millisecond
	maxUnzippedBytes = 512 << 20
	environmentMem   = 2 << 30
	environmentCPUs  = 2_000_000_000
	dirPerm          = 0o755
	logPortLabel     = "lambdaweb"
	preloadName      = ".gopherstack-lambdaweb-preload.cjs"
	// nodeHeaderFlag raises Node's 16 KiB header limit to the platform's 128 KiB, as the managed runtimes do.
	nodeHeaderFlag = "--max-http-header-size=131072"
	filePerm       = 0o644
)

//go:embed preload.cjs
var preloadScript []byte

var (
	errListenTimeout = errors.New("application did not start listening")
	errZipTooLarge   = errors.New("deployment package exceeds the unzipped size limit")
	errZipSlip       = errors.New("deployment package entry escapes the extraction directory")
)

// Runtime is the slice of the container runtime the launcher uses.
type Runtime interface {
	Ping(ctx context.Context) error
	HasImage(ctx context.Context, imageRef string) (bool, error)
	PullImage(ctx context.Context, imageRef string) error
	CreateAndStart(ctx context.Context, spec container.Spec) (string, error)
	StopAndRemove(ctx context.Context, containerID string) error
}

// DockerConfig configures the docker launcher.
type DockerConfig struct {
	Runtime Runtime
	Ports   *portalloc.Allocator
	Image   string
	Host    string
	// ListenTimeout bounds how long a started app has to begin listening; zero means 10s.
	ListenTimeout time.Duration
}

type dockerLauncher struct {
	b   *InMemoryBackend
	cfg DockerConfig
}

// NewDockerLauncher returns a Launcher running each revision in a node container.
func NewDockerLauncher(b *InMemoryBackend, cfg DockerConfig) Launcher {
	if cfg.Image == "" {
		cfg.Image = defaultRuntimeImage
	}

	if cfg.Host == "" {
		cfg.Host = container.LoopbackHost
	}

	if cfg.ListenTimeout <= 0 {
		cfg.ListenTimeout = listenTimeout
	}

	return &dockerLauncher{b: b, cfg: cfg}
}

type dockerEnv struct {
	l       *dockerLauncher
	cancel  context.CancelFunc
	host    string
	codeDir string
	id      string
	port    int
}

func (e *dockerEnv) Addr() (string, int) { return e.host, e.port }

func (e *dockerEnv) Close(ctx context.Context) {
	e.cancel()
	_ = e.l.cfg.Runtime.StopAndRemove(ctx, e.id)

	portalloc.ReleaseTo(e.l.cfg.Ports, e.port)

	if e.codeDir != "" {
		_ = os.RemoveAll(e.codeDir)
	}
}

// Stats samples the container's CPU time and memory use.
func (e *dockerEnv) Stats(ctx context.Context) (EnvStats, bool) {
	sr, ok := e.l.cfg.Runtime.(container.StatsReader)
	if !ok {
		return EnvStats{}, false
	}

	st, err := sr.Stats(ctx, e.id)
	if err != nil {
		return EnvStats{}, false
	}

	return EnvStats{
		CPUTime:         time.Duration(st.CPUTimeNanos), //nolint:gosec // cumulative ns
		MemoryBytes:     st.MemoryBytes,
		PeakMemoryBytes: st.MemoryPeakBytes,
	}, true
}

// CloseWithin sends SIGTERM and gives the app grace to exit before it is killed.
func (e *dockerEnv) CloseWithin(ctx context.Context, grace time.Duration) bool {
	gs, ok := e.l.cfg.Runtime.(container.GracefulStopper)
	if !ok {
		e.Close(ctx)

		return true
	}

	e.cancel()

	killed, err := gs.StopAndRemoveWithin(ctx, e.id, grace)
	if err != nil {
		_ = e.l.cfg.Runtime.StopAndRemove(ctx, e.id)
	}

	portalloc.ReleaseTo(e.l.cfg.Ports, e.port)

	if e.codeDir != "" {
		_ = os.RemoveAll(e.codeDir)
	}

	return !killed
}

// followLogs delivers the container's stdout and stderr lines to out.
func (l *dockerLauncher) followLogs(ctx context.Context, out func(stderr bool, line string), id string) {
	streamer, ok := l.cfg.Runtime.(container.LogStreamer)
	if !ok || out == nil {
		return
	}

	stdout := &lineSplitter{emit: func(line string) { out(false, line) }}
	stderr := &lineSplitter{emit: func(line string) { out(true, line) }}

	go func() {
		_ = streamer.StreamLogs(ctx, id, stdout, stderr)
		stdout.flush()
		stderr.flush()
	}()
}

// Launch implements Launcher.
func (l *dockerLauncher) Launch(ctx context.Context, spec LaunchSpec) (Environment, error) {
	if err := l.ensureRuntime(ctx); err != nil {
		return nil, err
	}

	rev := spec.Revision
	codes, _, creds, endpointURL := l.b.environmentServices()

	if codes == nil {
		return nil, fmt.Errorf("%w: no S3 backend is wired", ErrCodeUnavailable)
	}

	zipData, err := codes.GetObject(ctx, rev.S3.Bucket, rev.S3.Key, rev.S3.VersionID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCodeUnavailable, err)
	}

	dir, err := extractZip(zipData)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCodeUnavailable, err)
	}

	//nolint:gosec // G306: the function code is mounted into the Lambda container (another uid)
	if err = os.WriteFile(filepath.Join(dir, preloadName), preloadScript, filePerm); err != nil {
		_ = os.RemoveAll(dir)

		return nil, fmt.Errorf("%w: %w", ErrCodeUnavailable, err)
	}

	region := spec.Region
	if region == "" {
		region = rev.Region
	}

	env := l.environmentVars(rev, region, creds, endpointURL)

	var port int

	id, err := container.CreateAndStartRetry(ctx, l.cfg.Runtime, func() (container.Spec, error) {
		p, aerr := portalloc.AcquireFrom(l.cfg.Ports, logPortLabel)
		if aerr != nil {
			return container.Spec{}, fmt.Errorf("host port: %w", aerr)
		}

		port = p

		return l.containerSpec(rev, dir, env, p), nil
	}, func() { portalloc.ReleaseTo(l.cfg.Ports, port) })
	if err != nil {
		_ = os.RemoveAll(dir)

		return nil, fmt.Errorf("start %s: %w", l.cfg.Image, err)
	}

	lctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	de := &dockerEnv{l: l, cancel: cancel, host: l.cfg.Host, codeDir: dir, id: id, port: port}

	if err = waitListening(ctx, net.JoinHostPort(l.cfg.Host, strconv.Itoa(port)), l.cfg.ListenTimeout); err != nil {
		de.Close(context.WithoutCancel(ctx))

		return nil, err
	}

	l.followLogs(lctx, spec.Output, id)

	return de, nil
}

// ensureRuntime proves the daemon answers and the image is local (pulling it when absent) before any container is
// created, so a host without a usable runtime fails the same way whether it has no socket or no registry.
func (l *dockerLauncher) ensureRuntime(ctx context.Context) error {
	if err := l.cfg.Runtime.Ping(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeUnavailable, err)
	}

	have, err := l.cfg.Runtime.HasImage(ctx, l.cfg.Image)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeUnavailable, err)
	}

	if have {
		return nil
	}

	if err = l.cfg.Runtime.PullImage(ctx, l.cfg.Image); err != nil {
		return fmt.Errorf("%w: %w", ErrRuntimeUnavailable, err)
	}

	return nil
}

func (l *dockerLauncher) containerSpec(rev *Revision, dir string, env []string, port int) container.Spec {
	entry := defaultEntry
	if v, ok := rev.ServiceConfig.EnvironmentVariables[entrypointEnvVar]; ok && v != "" {
		entry = v
	}

	return container.Spec{
		Name:  "gopherstack-lambdaweb-" + rev.FunctionName + "-" + rev.ID + "-" + strconv.Itoa(port),
		Image: l.cfg.Image, Env: env, WorkingDir: taskRoot,
		Cmd:    []string{"node", nodeHeaderFlag, "--require", taskRoot + "/" + preloadName, entry},
		Mounts: []string{dir + ":" + taskRoot + ":ro"}, MemoryBytes: environmentMem, NanoCPUs: environmentCPUs,
		Ports: []string{container.PortSpec(container.BindHostFor(l.cfg.Host), strconv.Itoa(port), appPort)},
	}
}

func (l *dockerLauncher) environmentVars(
	rev *Revision, region string, creds CredentialIssuer, endpointURL string,
) []string {
	vars := map[string]string{
		"AWS_REGION": region, "AWS_DEFAULT_REGION": region, "TZ": ":UTC",
	}

	if endpointURL != "" {
		vars["AWS_ENDPOINT_URL"] = endpointURL
	}

	if creds != nil {
		role, session := rev.ServiceConfig.ExecutionRoleArn, "web-function-"+rev.FunctionName
		if c, err := creds.IssueCredentials(role, session); err == nil {
			vars["AWS_ACCESS_KEY_ID"], vars["AWS_SECRET_ACCESS_KEY"] = c.AccessKeyID, c.SecretAccessKey
			vars["AWS_SESSION_TOKEN"] = c.SessionToken
		}
	}

	maps.Copy(vars, rev.ServiceConfig.EnvironmentVariables)

	vars["AWS_LAMBDA_HTTP_ENDPOINT"] = "0.0.0.0:" + appPort

	out := make([]string, 0, len(vars))
	for k, v := range vars {
		out = append(out, k+"="+v)
	}

	return out
}

// waitListening polls until addr holds a connection open: the docker proxy accepts and then closes when the app
// is not yet listening, so an immediate EOF means "not ready" and a quiet connection means "listening".
func waitListening(ctx context.Context, addr string, limit time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	tick := time.NewTicker(listenTick)
	defer tick.Stop()

	for {
		if listening(ctx, addr) {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("%w within %s", errListenTimeout, limit)
		case <-tick.C:
		}
	}
}

func listening(ctx context.Context, addr string) bool {
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(probeReadWindow))

	var one [1]byte

	_, err = conn.Read(one[:])

	var ne net.Error

	return errors.As(err, &ne) && ne.Timeout()
}

func extractZip(data []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open zip: %w", err)
	}

	dir, err := os.MkdirTemp("", "gopherstack-lambdaweb-*")
	if err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}

	var total int64

	for _, f := range r.File {
		n, xerr := extractEntry(dir, f, maxUnzippedBytes-total)
		if xerr != nil {
			_ = os.RemoveAll(dir)

			return "", xerr
		}

		total += n
	}

	return dir, nil
}

func extractEntry(dir string, f *zip.File, budget int64) (int64, error) {
	dest := filepath.Join(dir, filepath.Clean(f.Name))
	if !strings.HasPrefix(dest, filepath.Clean(dir)+string(filepath.Separator)) {
		return 0, fmt.Errorf("%w: %q", errZipSlip, f.Name)
	}

	if f.FileInfo().IsDir() {
		//nolint:gosec // G301: the function code is mounted into the Lambda container (another uid)
		return 0, os.MkdirAll(dest, dirPerm)
	}

	//nolint:gosec // G301: the function code is mounted into the Lambda container (another uid)
	if err := os.MkdirAll(filepath.Dir(dest), dirPerm); err != nil {
		return 0, fmt.Errorf("mkdir: %w", err)
	}

	src, err := f.Open()
	if err != nil {
		return 0, fmt.Errorf("open entry %q: %w", f.Name, err)
	}
	defer src.Close()

	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode()|0o444)
	if err != nil {
		return 0, fmt.Errorf("create %q: %w", dest, err)
	}
	defer out.Close()

	n, err := io.Copy(out, io.LimitReader(src, budget+1))
	if err != nil {
		return n, fmt.Errorf("write %q: %w", dest, err)
	}

	if n > budget {
		return n, errZipTooLarge
	}

	return n, nil
}
