//go:build smoke

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// The material must be a native sibling behind WKWebView.
func glassStyle(w *mygo.Window) int {
	style := -1
	mygo.RunOnMain(func() {
		parent := objc.ID(w.Page().NativeHandle()).Send(objc.RegisterName("superview"))
		children := parent.Send(objc.RegisterName("subviews"))
		for i := range int(children.Send(objc.RegisterName("count"))) {
			view := children.Send(objc.RegisterName("objectAtIndex:"), uintptr(i))
			if objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), objc.GetClass("NSGlassEffectView")) {
				style = int(view.Send(objc.RegisterName("style")))
				break
			}
		}
	})
	return style
}

func main() {
	dir, e := os.MkdirTemp("", "menvia-smoke-")
	if e != nil {
		panic(e)
	}
	defer os.RemoveAll(dir)
	// Keep smoke language changes isolated from the user's macOS defaults.
	if err := os.Setenv("MYGO_LOCALE", "zh-Hans"); err != nil {
		panic(err)
	}
	c := configure(dir)
	mygo.App.SetName("Menvia Integration")
	mygo.App.SetLanguages(languages...)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.Bind(c)
	completed := false
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(dashboardOptions(defaultAppearance))
		// Override just this hidden NSWindow, regardless of the desktop theme.
		name := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "NSAppearanceNameAqua\x00")
		light := objc.ID(objc.GetClass("NSAppearance")).Send(objc.RegisterName("appearanceNamed:"), name)
		objc.ID(w.NativeHandle()).Send(objc.RegisterName("setAppearance:"), light)
		tray, e := mygo.NewTray(mygo.TrayOptions{Icon: icon(), IconIsTemplate: true, ToolTip: "Menvia 验证"})
		if e != nil {
			panic(e)
		}
		quick := c.newPanel(tray, true)
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })

		c.window = w
		w.Page().LoadHTML(surface("overview", defaultAppearance, false), "")
		go func() {
			defer mygo.App.Quit()
			time.Sleep(1600 * time.Millisecond)
			for _, id := range views {
				_, e := w.Page().Eval(fmt.Sprintf(`window.dispatchEvent(new CustomEvent("navigate",{detail:%q}))`, id))
				if e != nil {
					fmt.Println(e)
					return
				}
				var result any
				for range 20 {
					time.Sleep(150 * time.Millisecond)
					result, e = w.Page().Eval(`(()=>{const main=document.querySelector('main');return [document.querySelector('h1')?.textContent,main?.scrollWidth<=main?.clientWidth+1,main?.innerText.length,!!main?.querySelector('.loading'),!!main?.querySelector('.warn'),!!main?.querySelector('.card,.hero')].join('|')})()`)
					if e != nil || strings.HasSuffix(fmt.Sprint(result), "|false|false|true") {
						break
					}
				}
				fmt.Println(id, result, e)
				if e != nil || !strings.Contains(fmt.Sprint(result), "|true|") || !strings.HasSuffix(fmt.Sprint(result), "|false|false|true") {
					return
				}
				if id == "clean" {
					// Exercise the real scan bridge using only the static task list.
					// The hidden WebView suspends timers, so refresh it explicitly.
					_, e = w.Page().Eval(`document.querySelector('.cleanPreviewCard[aria-label="扫描 系统维护任务"]').click()`)
					if e != nil {
						fmt.Println(e)
						return
					}
					for range 20 {
						time.Sleep(100 * time.Millisecond)
						result, e = w.Page().Eval(`(() => {
							window.dispatchEvent(new Event('clean-refresh'));
							const root = document.querySelector('.cleanAccordion');
							return root?.querySelectorAll('.cleanRow').length === 3 &&
								!root.querySelector('input:checked') &&
								root.querySelector('.cleanBar button.danger')?.disabled &&
								root.innerText.split('未扫描').length === 8;
						})()`)
						if e != nil || result == true {
							break
						}
					}
					fmt.Println("native maintenance preview", result, e)
					if e != nil || result != true {
						return
					}
				}
				if id == "auto" {
					ok, err := w.Page().Eval(`(async () => {
						const cards = document.querySelectorAll(".preset");
						if (cards.length !== 4 || !matchMedia("(prefers-color-scheme: light)").matches) return false;
						const url = getComputedStyle(cards[0], "::before").backgroundImage.match(/data:image\/webp;base64,[a-z0-9+/=]+/i);
						if (!url) return false;
						const image = new Image();
						image.src = url[0];
						await image.decode();
						return image.naturalWidth === image.naturalHeight * 3;
					})()`)
					fmt.Println("WebKit light artwork", ok, err)
					if ok != true || err != nil {
						return
					}
					if file := os.Getenv("MENVIA_SCENES_PREVIEW"); file != "" {
						// WebKit pauses the animation timeline for an ordered-out window.
						if _, err := w.Page().Eval(`document.getAnimations().forEach(a => a.finish())`); err != nil {
							panic(err)
						}
						// Let the snapshot compositor receive the decoded background tiles.
						time.Sleep(350 * time.Millisecond)
						png, err := w.CapturePage()
						if err != nil {
							panic(err)
						}
						if err := os.WriteFile(file, png, 0600); err != nil {
							panic(err)
						}
					}
					// Use a temporary configuration, no actual icon changes,
					// timers or saved preferences for this one-off run.
					result, e = w.Page().Eval(`(async () => {
						const invoke = (name, ...args) => window.mygo.call("Control." + name, ...args);
						const status = await invoke("MenuState");
						if (status.Layout.Click !== "menu" || status.SwitchOn !== false) return false;
						const rule = {Name:"Smoke",When:"manual",Menu:"none",Mode:"cpu",Revert:true};
						await invoke("RunOnce",rule);
						const live = await invoke("Automations");
						const mode = (await invoke("Settings")).Mode;
						await invoke("StopScene");
						const after = await invoke("Automations");
						return live.Active === 1 && live.Temporary && live.Rules[0].Name === "Smoke" &&
							mode === "cpu" && !after.Active && !after.Temporary && !after.Rules?.length &&
							(await invoke("Settings")).Mode === "icon";
					})()`)
					fmt.Println("WebKit reversible one-off scene", result, e)
					if e != nil || result != true {
						return
					}
				}
			}
			for _, test := range []struct {
				material string
				style    int
			}{{"glass", 0}, {"solid", -1}, {"clear", 1}, {"glass", 0}} {
				_, err := w.Page().Eval(fmt.Sprintf(`document.querySelector('[data-style="%s"]').click()`, test.material))
				for range 30 {
					if c.Settings().Appearance.Material == test.material && glassStyle(w) == test.style {
						break
					}
					time.Sleep(40 * time.Millisecond)
				}
				style := glassStyle(w)
				fmt.Println("native material", test.material, style, err)
				if err != nil || c.Settings().Appearance.Material != test.material || style != test.style {
					return
				}
			}
			if err := tray.SetIcon(trayIcon(true), true); err != nil {
				fmt.Println("tray icon on", err)
				return
			}
			if err := tray.SetIcon(trayIcon(false), true); err != nil {
				fmt.Println("tray icon off", err)
				return
			}
			fmt.Println("tray switch icons updated")
			if quick.Page() != nil {
				fmt.Println("unexpected web page in native panel")
				return
			}
			fmt.Println("native panel created")
			result, e := w.Page().Eval(`(async () => {
				const invoke = (name, ...args) => window.mygo.call("Control." + name, ...args);
				await invoke("Save", "gpu", []);
				const p = await invoke("Settings");
				const s = await invoke("Snapshot");
				const update = await invoke("SnapshotSince", false, s.Sequence - 1);
				const clean = await invoke("CleanScanUpdate", 0);
				return p.Mode === "gpu" && s.Stats.RAM > 0 && s.Stats.Disk > 0 && s.History.length > 1 &&
					update.History.length === update.Sequence - s.Sequence + 1 && clean.Report.Phase === "完成";
			})()`)
			fmt.Println("native data and temp settings", result, e)
			if result != true || e != nil {
				return
			}
			result, e = w.Page().Eval(`(async()=>{const value=await window.mygo.call("Control.SetLanguage","de"); return value.Locale==="de" && value.Choice==="de" && value.Messages["设置"]==="Einstellungen";})()`)
			if result != true || e != nil {
				fmt.Println("switch language", result, e)
				return
			}
			time.Sleep(400 * time.Millisecond)
			result, e = w.Page().Eval(`document.documentElement.lang==="de" && document.querySelector("h1")?.textContent==="Tiefenreinigung"`)
			fmt.Println("native language event", result, e)
			completed = result == true && e == nil
		}()
		time.AfterFunc(25*time.Second, mygo.App.Quit)
	})
	if err := mygo.App.Run(); err != nil {
		panic(err)
	}
	if !completed {
		panic("integration check failed")
	}
}
