//go:build darwin

package darwin

import (
	"bytes"
	"debug/macho"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/preemynence/macspace/internal/models"
)

// sfDataless mirrors Darwin's SF_DATALESS flag in <sys/stat.h>.
// Files with this flag are evicted cloud placeholders (e.g. iCloud Drive).
const sfDataless uint32 = 0x40000000

// FileStat wraps Darwin-specific lstat metadata.
type FileStat struct {
	LogicalSize        int64
	AllocatedSize      int64
	Dev                uint64
	Ino                uint64
	Nlink              uint64
	Mode               uint32
	ModTimeUnixNano    int64
	Flags              uint32
	IsDir              bool
	IsSymlink          bool
	IsRegular          bool
	IsCloudPlaceholder bool
	IsSparse           bool
}

// LstatFile returns Darwin-aware metadata without following symlinks.
func LstatFile(path string) (FileStat, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return FileStat{}, err
	}
	mode := uint32(st.Mode)
	isDir := (mode & syscall.S_IFMT) == syscall.S_IFDIR
	isLink := (mode & syscall.S_IFMT) == syscall.S_IFLNK
	isReg := (mode & syscall.S_IFMT) == syscall.S_IFREG
	alloc := st.Blocks * 512
	isCloud := (st.Flags & sfDataless) != 0
	isSparse := isReg && !isCloud && st.Size > 0 && alloc < st.Size
	return FileStat{
		LogicalSize:        st.Size,
		AllocatedSize:      alloc,
		Dev:                uint64(st.Dev),
		Ino:                st.Ino,
		Nlink:              uint64(st.Nlink),
		Mode:               mode,
		ModTimeUnixNano:    st.Mtimespec.Nano(),
		Flags:              st.Flags,
		IsDir:              isDir,
		IsSymlink:          isLink,
		IsRegular:          isReg,
		IsCloudPlaceholder: isCloud,
		IsSparse:           isSparse,
	}, nil
}

// ToIdentity converts a FileStat to a comparable FileIdentity.
func (s FileStat) ToIdentity() models.FileIdentity {
	return models.FileIdentity{
		Dev:     s.Dev,
		Ino:     s.Ino,
		Mode:    s.Mode,
		Size:    s.LogicalSize,
		ModTime: s.ModTimeUnixNano,
		IsDir:   s.IsDir,
		IsLink:  s.IsSymlink,
	}
}

// PrimaryVolumeInfo returns accurate disk usage for the user's primary APFS volume.
// On macOS Catalina+, /System/Volumes/Data holds user data and shares the container with /.
func PrimaryVolumeInfo() (models.VolumeInfo, error) {
	target := "/System/Volumes/Data"
	if _, err := os.Stat(target); err != nil {
		target = "/"
	}
	return VolumeInfoForPath(target)
}

// VolumeInfoForPath queries statfs for the filesystem containing path.
func VolumeInfoForPath(path string) (models.VolumeInfo, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return models.VolumeInfo{}, fmt.Errorf("statfs %q: %w", path, err)
	}
	var st syscall.Stat_t
	var devID uint64
	if err := syscall.Stat(path, &st); err == nil {
		devID = uint64(st.Dev)
	}
	bsize := uint64(fs.Bsize)
	total := fs.Blocks * bsize
	avail := fs.Bavail * bsize
	var used uint64
	if total >= fs.Bfree*bsize {
		used = total - fs.Bfree*bsize
	}
	// On macOS APFS, container used space is more accurately represented by total - available
	// when purgeable/system snapshots exist, so we note shared container semantics clearly.
	var pct float64
	if total > 0 {
		pct = float64(total-avail) / float64(total) * 100
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
	}

	mountPoint := cstr(unsafe.Slice((*byte)(unsafe.Pointer(&fs.Mntonname[0])), len(fs.Mntonname)))
	fsType := cstr(unsafe.Slice((*byte)(unsafe.Pointer(&fs.Fstypename[0])), len(fs.Fstypename)))
	displayName := "Macintosh HD"
	if mountPoint != "/" && mountPoint != "/System/Volumes/Data" {
		displayName = filepath.Base(mountPoint)
	}
	shared := strings.EqualFold(fsType, "apfs") && (mountPoint == "/" || mountPoint == "/System/Volumes/Data")

	return models.VolumeInfo{
		MountPoint:      mountPoint,
		DisplayName:     displayName,
		Filesystem:      strings.ToUpper(fsType),
		TotalBytes:      total,
		UsedBytes:       used,
		AvailableBytes:  avail,
		UsedPercent:     pct,
		DeviceID:        devID,
		IsRoot:          mountPoint == "/" || mountPoint == "/System/Volumes/Data",
		IsInternal:      true,
		SharedContainer: shared,
		Notes:           "APFS container capacity is shared across system volumes, snapshots, and user data.",
	}, nil
}

// ListVolumes returns deduplicated mounted volumes suitable for display.
func ListVolumes() []models.VolumeInfo {
	primary, err := PrimaryVolumeInfo()
	var out []models.VolumeInfo
	if err == nil {
		out = append(out, primary)
	}
	entries, err := os.ReadDir("/Volumes")
	if err != nil {
		return out
	}
	seenDev := map[uint64]bool{}
	if err == nil {
		seenDev[primary.DeviceID] = true
	}
	for _, e := range entries {
		p := filepath.Join("/Volumes", e.Name())
		// Skip symlink to / (e.g. /Volumes/Macintosh HD)
		info, err := os.Lstat(p)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		vi, err := VolumeInfoForPath(p)
		if err != nil || seenDev[vi.DeviceID] {
			continue
		}
		seenDev[vi.DeviceID] = true
		vi.IsInternal = false
		vi.IsRoot = false
		vi.SharedContainer = false
		vi.Notes = "External or virtual volume."
		out = append(out, vi)
	}
	return out
}

// RevealInFinder opens Finder with the validated path selected.
// Callers MUST pass only security-validated absolute paths.
func RevealInFinder(validatedAbsPath string) error {
	if validatedAbsPath == "" || !filepath.IsAbs(validatedAbsPath) || strings.ContainsRune(validatedAbsPath, 0) {
		return errors.New("invalid path for Reveal in Finder")
	}
	cmd := exec.Command("/usr/bin/open", "-R", "--", validatedAbsPath)
	return cmd.Run()
}

// OpenDirectory opens a validated directory in Finder.
func OpenDirectory(validatedAbsDir string) error {
	if validatedAbsDir == "" || !filepath.IsAbs(validatedAbsDir) || strings.ContainsRune(validatedAbsDir, 0) {
		return errors.New("invalid directory path")
	}
	cmd := exec.Command("/usr/bin/open", "--", validatedAbsDir)
	return cmd.Run()
}

// OSVersion returns the macOS product version (e.g. "27.3").
func OSVersion() string {
	out, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

// DetectBinaryArch inspects a Mach-O executable to report arm64 / x86_64 / Universal.
func DetectBinaryArch(binPath string) string {
	if fat, err := macho.OpenFat(binPath); err == nil {
		defer fat.Close()
		var arches []string
		for _, a := range fat.Arches {
			arches = append(arches, archName(a.Cpu))
		}
		if len(arches) > 1 {
			return "Universal (" + strings.Join(arches, ", ") + ")"
		}
		if len(arches) == 1 {
			return arches[0]
		}
	}
	if f, err := macho.Open(binPath); err == nil {
		defer f.Close()
		return archName(f.Cpu)
	}
	return "Unknown"
}

func archName(cpu macho.Cpu) string {
	switch cpu {
	case macho.CpuArm64:
		return "Apple Silicon (arm64)"
	case macho.CpuAmd64:
		return "Intel (x86_64)"
	default:
		return cpu.String()
	}
}

// ParsePlistKeys reads a plist file via /usr/bin/plutil -convert xml1 if binary, or directly if XML.
// Returns an error if parsing fails.
func ReadPlistXML(plistPath string) ([]byte, error) {
	data, err := os.ReadFile(plistPath)
	if err != nil {
		return nil, err
	}
	if bytes.HasPrefix(data, []byte("bplist")) {
		cmd := exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", "--", plistPath)
		xmlData, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("convert binary plist: %w", err)
		}
		return xmlData, nil
	}
	return data, nil
}

// IsPermissionError returns true for EACCES / EPERM errors caused by Unix or macOS TCC.
func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, os.ErrPermission) ||
		errors.Is(err, syscall.EPERM) ||
		errors.Is(err, syscall.EACCES)
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}
