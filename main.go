// 屏幕颜色块自动点击器（Windows）
//
// 功能概述：
// - 在所有活动显示器上截屏扫描，寻找指定颜色的矩形块（宽×高）。
// - 找到后将鼠标移动到块中心并模拟一次左键点击，直至屏幕上不再存在匹配块或手动停止。
// - 支持热键：Ctrl+B 开始，Ctrl+M 停止；操作过程与结束均有系统提示音。
//
// 平台与依赖：
// - 仅支持 Windows，使用 Win32 API（user32.dll）进行鼠标与热键控制。
// - 依赖 github.com/kbinani/screenshot 进行多显示器截屏。
//
// 使用流程：
// 1) 启动程序后输入颜色 ID（来源于内置 colorLib）。
// 2) 输入方块大小（例如 9x9），用于匹配屏幕上的整色矩形区域。
// 3) 按 Ctrl+B 开始自动点击；按 Ctrl+M 停止或当未找到目标块时自动停止。
package main

import (
	"bufio"
	"context"
	"fmt"
	"image"
	"image/color"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/kbinani/screenshot"
)

type RGB struct {
	R uint8
	G uint8
	B uint8
}

// colorLib 为内置颜色库，键为颜色 ID，值为对应的 RGB 颜色。
// 可根据实际需求扩展或调整颜色映射。
var colorLib = map[int]RGB{
	0:  {R: 0, G: 0, B: 0},
	1:  {R: 0, G: 0, B: 0},
	2:  {R: 60, G: 60, B: 60},
	3:  {R: 120, G: 120, B: 120},
	4:  {R: 210, G: 210, B: 210},
	5:  {R: 255, G: 255, B: 255},
	6:  {R: 96, G: 0, B: 24},
	7:  {R: 237, G: 28, B: 36},
	8:  {R: 255, G: 127, B: 39},
	9:  {R: 246, G: 170, B: 9},
	10: {R: 249, G: 221, B: 59},
	11: {R: 255, G: 250, B: 188},
	12: {R: 14, G: 185, B: 104},
	13: {R: 19, G: 230, B: 123},
	14: {R: 135, G: 255, B: 94},
	15: {R: 12, G: 129, B: 110},
	16: {R: 16, G: 174, B: 166},
	17: {R: 19, G: 225, B: 190},
	18: {R: 40, G: 80, B: 158},
	19: {R: 64, G: 147, B: 228},
	20: {R: 96, G: 247, B: 242},
	21: {R: 107, G: 80, B: 246},
	22: {R: 153, G: 177, B: 251},
	23: {R: 120, G: 12, B: 153},
	24: {R: 170, G: 56, B: 185},
	25: {R: 224, G: 159, B: 249},
	26: {R: 203, G: 0, B: 122},
	27: {R: 236, G: 31, B: 128},
	28: {R: 243, G: 141, B: 169},
	29: {R: 104, G: 70, B: 52},
	30: {R: 149, G: 104, B: 42},
	31: {R: 248, G: 178, B: 119},
	32: {R: 170, G: 170, B: 170},
	33: {R: 165, G: 14, B: 30},
	34: {R: 250, G: 128, B: 114},
	35: {R: 228, G: 92, B: 26},
	36: {R: 214, G: 181, B: 148},
	37: {R: 156, G: 132, B: 49},
	38: {R: 197, G: 173, B: 49},
	39: {R: 232, G: 212, B: 95},
	40: {R: 74, G: 107, B: 58},
	41: {R: 90, G: 148, B: 74},
	42: {R: 132, G: 197, B: 115},
	43: {R: 15, G: 121, B: 159},
	44: {R: 187, G: 250, B: 242},
	45: {R: 125, G: 199, B: 255},
	46: {R: 77, G: 49, B: 184},
	47: {R: 74, G: 66, B: 132},
	48: {R: 122, G: 113, B: 196},
	49: {R: 181, G: 174, B: 241},
	50: {R: 219, G: 164, B: 99},
	51: {R: 209, G: 128, B: 81},
	52: {R: 255, G: 197, B: 165},
	53: {R: 155, G: 82, B: 73},
	54: {R: 209, G: 128, B: 120},
	55: {R: 250, G: 182, B: 164},
	56: {R: 123, G: 99, B: 82},
	57: {R: 156, G: 132, B: 107},
	58: {R: 51, G: 57, B: 65},
	59: {R: 109, G: 117, B: 141},
	60: {R: 179, G: 185, B: 209},
	61: {R: 109, G: 100, B: 63},
	62: {R: 148, G: 140, B: 107},
	63: {R: 205, G: 197, B: 158},
}

var (
    user32               = syscall.NewLazyDLL("user32.dll")
    procSetCursorPos     = user32.NewProc("SetCursorPos")
    procMouseEvent       = user32.NewProc("mouse_event")
    procRegisterHotKey   = user32.NewProc("RegisterHotKey")
    procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
    procGetMessageW      = user32.NewProc("GetMessageW")
    procMessageBeep      = user32.NewProc("MessageBeep")
    procGetDC            = user32.NewProc("GetDC")
    procReleaseDC        = user32.NewProc("ReleaseDC")
    procSetProcessDPIAware = user32.NewProc("SetProcessDPIAware")
    shcore               = syscall.NewLazyDLL("Shcore.dll")
    procSetProcessDpiAwareness = shcore.NewProc("SetProcessDpiAwareness")
    gdi32                = syscall.NewLazyDLL("gdi32.dll")
    procGetDeviceCaps    = gdi32.NewProc("GetDeviceCaps")
)

// Win32 常量与虚拟键：
// - modControl: 组合键中的 Ctrl 修饰符。
// - wmHotkey: 窗口消息的热键通知。
// - vkB/vkM: 键盘 'B'/'M' 的虚拟键码。
// - mouseeventfLeftDown/Up: 鼠标左键按下/抬起事件标志。
// - mbOK: 系统提示音类型（MessageBeep 参数）。
const (
	modControl          = 0x0002
	wmHotkey            = 0x0312
	vkB                 = 0x42
	vkM                 = 0x4D
	mouseeventfLeftDown = 0x0002
	mouseeventfLeftUp   = 0x0004
	mbOK                = 0x00000000
)

// POINT 为 Win32 坐标结构，单位为屏幕像素。
type POINT struct {
	X int32
	Y int32
}

// MSG 为 Win32 消息结构，用于接收热键消息等。
type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

// messageBeep 播放系统提示音，用于开始/停止或结束提醒。
func messageBeep() {
    procMessageBeep.Call(uintptr(mbOK))
}

func initDPIAwareness() {
    procSetProcessDpiAwareness.Call(uintptr(2))
    procSetProcessDPIAware.Call()
}

func systemScalePercent() int {
    hdc, _, _ := procGetDC.Call(0)
    if hdc == 0 {
        return 100
    }
    dpiX, _, _ := procGetDeviceCaps.Call(hdc, uintptr(88))
    procReleaseDC.Call(0, hdc)
    if dpiX == 0 {
        return 100
    }
    return int(dpiX) * 100 / 96
}

// registerHotkeys 注册全局热键：
// - Ctrl+B：向 startCh 发送开始信号；
// - Ctrl+M：向 stopCh 发送停止信号；
// 通过消息循环（GetMessageW）监听 WM_HOTKEY 并分发。
func registerHotkeys(startCh chan struct{}, stopCh chan struct{}) {
	procRegisterHotKey.Call(0, uintptr(1), uintptr(modControl), uintptr(vkB))
	procRegisterHotKey.Call(0, uintptr(2), uintptr(modControl), uintptr(vkM))
	var msg MSG
	for {
		r1, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r1) == 0 {
			break
		}
		if msg.Message == wmHotkey {
			if msg.WParam == 1 {
				messageBeep()
				select {
				case startCh <- struct{}{}:
				default:
				}
			} else if msg.WParam == 2 {
				messageBeep()
				select {
				case stopCh <- struct{}{}:
				default:
				}
			}
		}
	}
}

// setCursorPos 将鼠标移动到屏幕坐标 `(x,y)`。
func setCursorPos(x, y int) {
	procSetCursorPos.Call(uintptr(int32(x)), uintptr(int32(y)))
}

// clickLeft 模拟一次鼠标左键点击（按下+抬起）。
func clickLeft() {
	procMouseEvent.Call(uintptr(mouseeventfLeftDown), 0, 0, 0, 0)
	procMouseEvent.Call(uintptr(mouseeventfLeftUp), 0, 0, 0, 0)
}

// colorsEqualRGBA 比较一个通用 `color.Color` 与目标 `RGB` 是否一致。
// 注意：当前实现未在扫描路径中使用，保留为备用或后续移除。
func colorsEqualRGBA(c color.Color, target RGB) bool {
	r, g, b, _ := c.RGBA()
	return uint8(r>>8) == target.R && uint8(g>>8) == target.G && uint8(b>>8) == target.B
}

// pixEquals 判断 RGBA 图像在 `(x,y)` 的像素是否与目标 `RGB` 完全匹配。
func pixEquals(img *image.RGBA, x, y int, target RGB) bool {
	i := img.PixOffset(x, y)
	p := img.Pix
	return p[i] == target.R && p[i+1] == target.G && p[i+2] == target.B
}

// isBlockAt 判断从起点 `(x,y)` 开始的 `bw×bh` 区域是否全部为目标色，
// 且该区域的四条边界（上/下/左/右）不存在同色像素，保证其为“独立块”。
func isBlockAt(img *image.RGBA, x, y int, target RGB, bw, bh int) bool {
	if x-1 < 0 || y-1 < 0 || x+bw >= img.Bounds().Dx() || y+bh >= img.Bounds().Dy() {
		return false
	}
	// 块内部全色检查
	for yy := 0; yy < bh; yy++ {
		for xx := 0; xx < bw; xx++ {
			if !pixEquals(img, x+xx, y+yy, target) {
				return false
			}
		}
	}
	// 上下边界排他检查：边界不应为目标色
	for xx := 0; xx < bw; xx++ {
		if pixEquals(img, x+xx, y-1, target) {
			return false
		}
		if pixEquals(img, x+xx, y+bh, target) {
			return false
		}
	}
	// 左右边界排他检查：边界不应为目标色
	for yy := 0; yy < bh; yy++ {
		if pixEquals(img, x-1, y+yy, target) {
			return false
		}
		if pixEquals(img, x+bw, y+yy, target) {
			return false
		}
	}
	return true
}

// findTargetBlock 扫描整张图像，寻找首个满足 `isBlockAt` 的块，
// 返回屏幕坐标系下的块中心点（基于显示器 `bounds` 偏移）。
func findTargetBlock(img *image.RGBA, bounds image.Rectangle, target RGB, bw, bh int) (image.Point, bool) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	for y := 0; y <= h-bh; y++ {
		for x := 0; x <= w-bw; x++ {
			if !pixEquals(img, x, y, target) {
				continue
			}
			if isBlockAt(img, x, y, target, bw, bh) {
				return image.Pt(bounds.Min.X+x+bw/2, bounds.Min.Y+y+bh/2), true
			}
		}
	}
	return image.Point{}, false
}

func buildIntegral(img *image.RGBA, target RGB) (int, int, []int) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	stride := w + 1
	integral := make([]int, stride*(h+1))
	for y := 0; y < h; y++ {
		rowSum := 0
		for x := 0; x < w; x++ {
			i := img.PixOffset(x, y)
			p := img.Pix
			v := 0
			if p[i] == target.R && p[i+1] == target.G && p[i+2] == target.B {
				v = 1
			}
			rowSum += v
			integral[(y+1)*stride+(x+1)] = integral[y*stride+(x+1)] + rowSum
		}
	}
	return w, h, integral
}

func rectSum(integral []int, stride, x, y, w, h int) int {
	x2 := x + w
	y2 := y + h
	return integral[y2*stride+x2] - integral[y*stride+x2] - integral[y2*stride+x] + integral[y*stride+x]
}

func findTargetBlockFast(img *image.RGBA, bounds image.Rectangle, target RGB, bw, bh int) (image.Point, bool) {
	w, h, integral := buildIntegral(img, target)
	stride := w + 1
	full := bw * bh
	for y := 0; y <= h-bh; y++ {
		for x := 0; x <= w-bw; x++ {
			if x-1 < 0 || y-1 < 0 || x+bw >= w || y+bh >= h {
				continue
			}
			if rectSum(integral, stride, x, y, bw, bh) != full {
				continue
			}
			if rectSum(integral, stride, x, y-1, bw, 1) != 0 {
				continue
			}
			if rectSum(integral, stride, x, y+bh, bw, 1) != 0 {
				continue
			}
			if rectSum(integral, stride, x-1, y, 1, bh) != 0 {
				continue
			}
			if rectSum(integral, stride, x+bw, y, 1, bh) != 0 {
				continue
			}
			return image.Pt(bounds.Min.X+x+bw/2, bounds.Min.Y+y+bh/2), true
		}
	}
	return image.Point{}, false
}

func findTargetBlockFastFlexible(img *image.RGBA, bounds image.Rectangle, target RGB, sizes [][2]int, startX, startY int) (image.Point, bool) {
    w, h, integral := buildIntegral(img, target)
    stride := w + 1
    clamp := func(v, lo, hi int) int {
        if v < lo { return lo }
        if v > hi { return hi }
        return v
    }
    sx := clamp(startX, 0, w-1)
    sy := clamp(startY, 0, h-1)
    check := func(x, y, bw, bh int) bool {
        if x-1 < 0 || y-1 < 0 || x+bw >= w || y+bh >= h { return false }
        full := bw * bh
        if rectSum(integral, stride, x, y, bw, bh) != full { return false }
        if rectSum(integral, stride, x, y-1, bw, 1) != 0 { return false }
        if rectSum(integral, stride, x, y+bh, bw, 1) != 0 { return false }
        if rectSum(integral, stride, x-1, y, 1, bh) != 0 { return false }
        if rectSum(integral, stride, x+bw, y, 1, bh) != 0 { return false }
        return true
    }
    for y := sy; y <= h-1; y++ {
        xStart := 0
        if y == sy { xStart = sx }
        for x := xStart; x <= w-1; x++ {
            for _, s := range sizes {
                bw, bh := s[0], s[1]
                if x <= w-bw && y <= h-bh {
                    if check(x, y, bw, bh) {
                        return image.Pt(bounds.Min.X+x+bw/2, bounds.Min.Y+y+bh/2), true
                    }
                }
            }
        }
    }
    for y := 0; y <= sy; y++ {
        xEnd := w-1
        if y == sy { xEnd = sx }
        for x := 0; x <= xEnd; x++ {
            for _, s := range sizes {
                bw, bh := s[0], s[1]
                if x <= w-bw && y <= h-bh {
                    if check(x, y, bw, bh) {
                        return image.Pt(bounds.Min.X+x+bw/2, bounds.Min.Y+y+bh/2), true
                    }
                }
            }
        }
    }
    return image.Point{}, false
}

// scanAndClickUntilNone 连续截屏扫描指定颜色块并点击，直到：
// 1) stopCtx 被取消；或
// 2) 所有显示器上均未找到目标块（将播放提示音并返回）。
// `interval` 控制点击间的最小时延，用于简单节流。
func scanAndClickUntilNone(target RGB, bw, bh int, interval time.Duration, maxCount int, stopCtx context.Context) {
    clickCount := 0
    pointMap := make(map[string]bool)
    lastStart := make(map[int]image.Point)
    for {
		// 统计本轮耗时以实现节流
		start := time.Now()
		select {
		case <-stopCtx.Done():
			messageBeep()
			return
		default:
		}
		found := false
		displays := screenshot.NumActiveDisplays()
		foundCh := make(chan image.Point, 1)
		done := make(chan struct{})
		var wg sync.WaitGroup
        ctx, cancel := context.WithCancel(stopCtx)
        for i := 0; i < displays; i++ {
            wg.Add(1)
            go func(i int) {
                defer wg.Done()
                select {
                case <-ctx.Done():
                    return
                default:
                }
                bounds := screenshot.GetDisplayBounds(i)
                img, err := screenshot.CaptureRect(bounds)
                if err != nil {
                    return
                }
                start := lastStart[i]
                sizes := make([][2]int, 0, 9)
                for _, wv := range []int{bw - 1, bw, bw + 1} {
                    for _, hv := range []int{bh - 1, bh, bh + 1} {
                        if wv >= 1 && hv >= 1 {
                            sizes = append(sizes, [2]int{wv, hv})
                        }
                    }
                }
                pt, ok := findTargetBlockFastFlexible(img, bounds, target, sizes, start.X, start.Y)
                if ok {
                    select {
                    case foundCh <- pt:
                        cancel()
                    default:
                    }
                }
            }(i)
        }
		go func() {
			wg.Wait()
			close(done)
		}()
		var pt image.Point
		select {
		case pt = <-foundCh:
			found = true
		case <-done:
		}
        if found {
            setCursorPos(pt.X, pt.Y)
            clickLeft()
            setCursorPos(0, 0)
            for i := 0; i < displays; i++ {
                lastStart[i] = pt
            }
            if maxCount > 0 {
                pointXYString := fmt.Sprintf("%d,%d", pt.X, pt.Y)
                if _, ok := pointMap[pointXYString]; !ok {
                    clickCount++
                }
                pointMap[pointXYString] = true
            }
            if maxCount > 0 && clickCount >= maxCount {
                log.Println("点击次数已达上限")
                messageBeep()
                return
            }
        }
		if !found {
			log.Println("未找到目标块")
			messageBeep()
			return
		}
		elapsed := time.Since(start)
		if elapsed < interval {
			// 简单节流：确保点击间隔不小于 interval
			time.Sleep(interval - elapsed)
		}
	}
}

// chooseColorID 读取用户输入的颜色 ID，并从 `colorLib` 返回对应的 RGB。
// 输入示例：`29`；错误输入将返回提示错误。
func chooseColorID() (RGB, error) {
	fmt.Print("请输入颜色ID（例如 29）: ")
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	id, err := strconv.Atoi(line)
	if err != nil {
		return RGB{}, fmt.Errorf("输入无效")
	}
	c, ok := colorLib[id]
	if !ok {
		return RGB{}, fmt.Errorf("不存在的颜色ID")
	}
	return c, nil
}

// main 为程序入口，负责：
// - 读取用户配置（颜色与块大小）；
// - 注册热键与提示；
// - 控制扫描协程的创建与取消，避免重复启动；
// - 基于通道事件驱动开始/停止。
func main() {
    initDPIAwareness()
    log.Printf("系统缩放: %d%%", systemScalePercent())
    target, err := chooseColorID()
	if err != nil {
		fmt.Println("选择失败,请输入正确的id")
		return
	}
	bw, bh, err := chooseBlockSize()
	if err != nil || bw < 1 || bh < 1 {
		bw, bh = 9, 9
	}
	maxCount, err := chooseMaxCount()
	if err != nil || maxCount < 1 {
		maxCount = 0
	}
	startCh := make(chan struct{}, 1)
	stopCh := make(chan struct{}, 1)
	go registerHotkeys(startCh, stopCh)
	fmt.Println("注册成功，ctrl+b 开始，ctrl+m 停止")
	var scanning int32
	var cancel context.CancelFunc
	for {
		select {
		case <-startCh:
			// 防重复启动：仅当当前未扫描时才创建新协程
			if atomic.CompareAndSwapInt32(&scanning, 0, 1) {
				ctx, c := context.WithCancel(context.Background())
				cancel = c
				log.Println("开始执行")
				go func() {
					scanAndClickUntilNone(target, bw, bh, 150*time.Millisecond, maxCount, ctx)
					log.Println("结束执行")
					atomic.StoreInt32(&scanning, 0)
				}()
			}
		case <-stopCh:
			// 优雅停止：触发取消函数以结束扫描协程
			if atomic.LoadInt32(&scanning) == 1 {
				if cancel != nil {
					cancel()
				}
			}
		}
	}
}

// chooseBlockSize 解析用户输入的方块尺寸字符串为宽高。
// 输入示例：`9x9` 或 `9x8`；解析失败将返回错误。
func chooseBlockSize() (int, int, error) {
	fmt.Print("请输入方块大小(例如 9x9 或 9x8): ")
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	parts := strings.Split(line, "x")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("格式无效")
	}
	w, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("输入无效")
	}
	return w, h, nil
}
func chooseMaxCount() (int, error) {
	fmt.Print("请输入最大执行次数(例如 100, 0表示无限制): ")
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	line = strings.TrimSpace(line)
	n, err := strconv.Atoi(line)
	if err != nil {
		return 0, fmt.Errorf("输入无效")
	}
	return n, nil
}
