package agent

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	p "github.com/nodahub/nodahub/internal/protocol"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const maxArchive = 256 << 20

func safeEntry(name string) bool {
	return !strings.ContainsAny(name, "\\:") && !strings.HasPrefix(name, "/") && !strings.Contains("/"+name+"/", "/../")
}
func copyBinary(w io.Writer, r io.Reader) error {
	n, e := io.Copy(w, io.LimitReader(r, maxArchive+1))
	if e == nil && (n == 0 || n > maxArchive) {
		return errors.New("invalid binary size")
	}
	return e
}

// Extract only the expected executable to a caller-owned file, never archive paths.
func extractBinary(archive string, zipped bool, name string, w io.Writer) error {
	found := false
	take := func(entry string, regular bool, open func() (io.ReadCloser, error)) error {
		if !safeEntry(entry) {
			return errors.New("unsafe archive path")
		}
		if path.Base(entry) != name {
			return nil
		}
		if !regular || found {
			return errors.New("invalid archive executable")
		}
		found = true
		r, e := open()
		if e != nil {
			return e
		}
		defer r.Close()
		return copyBinary(w, r)
	}
	if zipped {
		z, e := zip.OpenReader(archive)
		if e != nil {
			return e
		}
		defer z.Close()
		for _, f := range z.File {
			if e = take(f.Name, f.Mode().IsRegular(), f.Open); e != nil {
				return e
			}
		}
	} else {
		f, e := os.Open(archive)
		if e != nil {
			return e
		}
		defer f.Close()
		gz, e := gzip.NewReader(f)
		if e != nil {
			return e
		}
		defer gz.Close()
		tr := tar.NewReader(io.LimitReader(gz, 2*maxArchive))
		for {
			h, e := tr.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if e = take(h.Name, h.Typeflag == tar.TypeReg, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); e != nil {
				return e
			}
		}
	}
	if !found {
		return errors.New("missing kernel executable")
	}
	return nil
}
func download(ctx context.Context, address string) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("release download: %s", resp.Status)
	}
	return resp.Body, nil
}
func (s *MultiKernelSupervisor) InstallKernel(parent context.Context, v p.InstallKernelPayload) error {
	k := s.kernels[v.KernelType]
	repo := map[string]string{"singbox": "SagerNet/sing-box", "xray": "XTLS/Xray-core"}[v.KernelType]
	if k == nil || repo == "" || v.ReleaseRepo != "" && repo != v.ReleaseRepo {
		return errors.New("unknown official release")
	}
	ctx, cancel := context.WithTimeout(parent, 110*time.Second)
	defer cancel()
	prefix := ""
	if v.GitHubProxy != "" {
		u, e := url.Parse(v.GitHubProxy)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return errors.New("invalid GitHub proxy")
		}
		prefix = strings.TrimRight(v.GitHubProxy, "/") + "/"
	}
	if v.Version == "latest" || v.Version == "" {
		r, e := download(ctx, prefix+"https://api.github.com/repos/"+repo+"/releases/latest")
		if e != nil {
			return e
		}
		var rel struct {
			Tag string `json:"tag_name"`
		}
		e = json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&rel)
		r.Close()
		if e != nil {
			return e
		}
		v.Version = rel.Tag
	}
	asset, e := k.driver.DownloadSpec(v.Version, runtime.GOOS, runtime.GOARCH)
	if e != nil {
		return e
	}
	dir := filepath.Dir(k.bin)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	stage, e := os.MkdirTemp(dir, "install-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "archive")
	r, e := download(ctx, prefix+asset)
	if e != nil {
		return e
	}
	defer r.Close()
	f, e := os.Create(archive)
	if e != nil {
		return e
	}
	h := sha256.New()
	e = copyBinary(io.MultiWriter(f, h), r)
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	if v.SHA256 != "" && !strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), v.SHA256) {
		return errors.New("archive sha256 mismatch")
	}
	bin := filepath.Join(stage, k.driver.BinaryName())
	f, e = os.OpenFile(bin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	e = extractBinary(archive, strings.HasSuffix(asset, ".zip"), k.driver.BinaryName(), f)
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	_, e = os.Stat(k.config())
	hasCfg := e == nil
	if hasCfg {
		if e = k.driver.Validate(ctx, bin, k.config()); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	backup := filepath.Join(stage, "old")
	had := false
	if _, e = os.Stat(k.bin); e == nil {
		if e = os.Link(k.bin, backup); e != nil {
			return e
		}
		had = true
	} else if !os.IsNotExist(e) {
		return e
	}
	k.stop()
	if e = os.Rename(bin, k.bin); e != nil {
		if had && hasCfg {
			e = errors.Join(e, k.start())
		}
		return e
	}
	ver, e := k.driver.Version(ctx, k.bin)
	if e == nil && hasCfg {
		e = k.launch(ctx, s.Observe)
	}
	if e != nil {
		k.stop()
		if !had {
			return errors.Join(e, os.Remove(k.bin))
		}
		if err := os.Rename(backup, k.bin); err != nil {
			return errors.Join(e, err)
		}
		if hasCfg {
			return errors.Join(e, k.start())
		}
		return e
	}
	k.state.Version = ver
	k.state.Installed = true
	k.state.LastError = ""
	return nil
}
