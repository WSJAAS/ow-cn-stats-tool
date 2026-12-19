// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/config"
)

const repositoryURL = "https://github.com/WSJAAS/ow-cn-stats-tool"

// Read the product version from the executable's VERSIONINFO. The test
// binary and a developer build without a resource have no release version.
var productVersion = sync.OnceValue(func() string {
	path, err := os.Executable()
	if err != nil {
		return "开发构建"
	}
	return executableVersion(path)
})

func executableVersion(path string) string {
	const dev = "开发构建"
	n, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || n == 0 || n > 1<<20 {
		return dev
	}
	data := make([]byte, n)
	block := unsafe.Pointer(&data[0])
	if windows.GetFileVersionInfo(path, 0, n, block) != nil {
		return dev
	}
	var info *windows.VS_FIXEDFILEINFO
	var size uint32
	if windows.VerQueryValue(block, "\\", unsafe.Pointer(&info), &size) != nil || info == nil || uintptr(size) < unsafe.Sizeof(*info) || info.Signature != 0xfeef04bd {
		return dev
	}
	hi, lo := info.ProductVersionMS, info.ProductVersionLS
	version := fmt.Sprintf("v%d.%d.%d", hi>>16, hi&0xffff, lo>>16)
	if lo&0xffff != 0 {
		version += fmt.Sprintf(".%d", lo&0xffff)
	}
	return version
}

// Only two fixed HTTPS URLs can reach the default browser. Never include
// diagnostics, local paths, account IDs, or other player data.
func (u *nativeUI) openRepository(issues bool) {
	link := repositoryURL
	if issues {
		link += "/issues"
	}
	if err := windows.ShellExecute(windows.Handle(u.a.hwnd), wide("open"), wide(link), nil, nil, windows.SW_SHOWNORMAL); err != nil {
		u.panelFeedback("无法打开默认浏览器，请复制仓库地址。", true)
	}
}

func (u *nativeUI) copyRepository() {
	if u.copyText(repositoryURL) {
		u.panelFeedback("已复制仓库地址", false)
	} else {
		u.panelFeedback("无法写入剪贴板，请稍后重试。", true)
	}
}

func (u *nativeUI) settingsFooter(x, y, w, h int) {
	u.box(x, y+h-43, w, 1, 0, u.c.edge)
	u.button("settings", "返回设置", x, y+h-34, 100, 34, "soft", u.openSettings)
	ink := u.c.good
	if u.panelIssue {
		ink = u.c.bad
	}
	text := u.panelMessage
	if u.panel == "privacy" && u.a.backend != nil && !u.panelBusy && !u.panelIssue {
		if issue := u.a.backend.ArchiveIssue(); issue != "" {
			text, ink = issue, u.c.bad
		}
	}
	u.right(x+110, y+h-34, w-110, 34, 13, ink, text)
}

func (u *nativeUI) drawAbout(x, y, w, h int) {
	edition, login := "纯原生版", "支持手动凭据登录，无需 WebView2。"
	if supportsScan {
		edition, login = "标准版", "仅官网扫码和短信登录按需使用 WebView2。"
	}
	gap := max(0, (h-325)/4)
	u.drawProductIcon(x, y+4, 56)
	u.text(x+72, y+2, w-214, 30, -20, u.c.ink, productTitle+"    "+productVersion())
	u.text(x+72, y+32, w-214, 26, 14, u.c.muted, edition+"   ·   Windows x64   ·   Go / Win32 / SQLite")
	u.button("gallery", "段位一览", x+w-122, y+12, 122, 36, "active", func() { u.openGallery("") })
	y0 := y + 72 + gap
	u.box(x, y0, w, 92, 10, u.c.soft)
	u.text(x+14, y0+8, w-28, 30, -14, u.c.ink, repositoryURL)
	u.button("repo", "打开仓库", x+14, y0+46, 100, 32, "primary", func() { u.openRepository(false) })
	u.button("issues", "问题反馈", x+124, y0+46, 100, 32, "active", func() { u.openRepository(true) })
	u.button("copyRepo", "复制地址", x+234, y0+46, 100, 32, "link", u.copyRepository)
	y0 += 102 + gap
	u.text(x, y0, w, 24, -14, u.c.ink, "开源与隐私")
	for i, line := range []string{
		"国服战绩社区工具，采用 GPL-3.0-only 许可，与暴雪、网易及网易大神无官方关联。",
		"仅查询账号有权访问的战绩。档案保存在本机，登录凭据由当前 Windows 用户加密。",
		login + "反馈问题时请勿附带凭据或个人数据。",
	} {
		u.text(x, y0+26+i*24, w, 24, 13, u.c.muted, line)
	}
	u.settingsFooter(x, y, w, h)
}

func (u *nativeUI) returnPrivacy(saved config.Settings) {
	u.openPanel("privacy")
	u.draft = saved
}

// Apply the privacy choice immediately, without committing any unsaved
// theme or keyboard changes. On a write failure the server restores prefs.
func (u *nativeUI) toggleArchive() {
	if u.panelBusy {
		return
	}
	id := u.panelID
	disable := !u.a.prefs.DisableArchive
	u.panelBusy = true
	u.panelFeedback("正在更新…", false)
	u.savePrefs(func(p *config.Settings) { p.DisableArchive = disable }, func(err error) {
		if id != u.panelID {
			return
		}
		u.panelBusy = false
		if err != nil {
			u.panelFeedback(err.Error(), true)
			return
		}
		u.draft.DisableArchive = disable
		if disable {
			u.panelFeedback("已停止自动保存，原有档案保留。", false)
		} else {
			u.panelFeedback("已开启本人档案自动保存。", false)
		}
	})
}

func (u *nativeUI) drawPrivacy(x, y, w, h int) {
	gap := max(0, (h-325)/3)
	label, state := "停止自动保存", "已开启"
	if u.a.prefs.DisableArchive {
		label, state = "开启自动保存", "已关闭"
	}
	toggle, manage, clear, purge := u.toggleArchive, u.openArchives, u.clearArchives, u.purge
	if u.panelBusy {
		toggle, manage, clear, purge = nil, nil, nil, nil
		state = "正在更新"
	}
	u.box(x, y, w, 92, 10, u.c.soft)
	u.text(x+14, y+8, w-170, 28, -15, u.c.ink, "本人档案自动保存   ·   "+state)
	u.button("archiveAuto", label, x+w-144, y+8, 130, 30, "active", toggle)
	u.text(x+14, y+40, w-28, 22, 13, u.c.muted, "此开关立即生效。自动保存仅记录已读取的本人战绩，其他玩家可手动建档。")
	u.text(x+14, y+62, w-28, 22, 13, u.c.muted, "开启期间，删除本人档案后再次读取本人资料会重新建档。")
	yy := y + 104 + gap
	u.text(x, yy, w-260, 26, -15, u.c.ink, "战绩档案   ·   profiles.db")
	u.text(x, yy+27, w, 23, 13, u.c.muted, "可在本机查询或逐人删除。清空档案会移除全部玩家的已存资料及对局。")
	u.button("archives", "管理档案", x+w-218, yy, 100, 30, "active", manage)
	u.button("clearArchives", "清空档案", x+w-108, yy, 108, 30, "danger", clear)
	yy += 61 + gap
	u.box(x, yy, w, 1, 0, u.c.edge)
	u.text(x, yy+9, w-168, 26, -15, u.c.ink, "玩家索引   ·   stats.db")
	u.text(x, yy+37, w, 23, 13, u.c.muted, "只清除收藏、备注、查询历史及同局索引，保留战绩档案和登录状态。")
	u.button("purge", "清空玩家索引", x+w-134, yy+9, 134, 30, "danger", purge)
	u.text(x, y+h-72, w, 24, 13, u.c.muted, "本地数据库含个人信息，请勿分享。退出登录后保留本机数据。")
	u.settingsFooter(x, y, w, h)
}
