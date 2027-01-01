package main

import (
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"log/slog"
	"strings"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"

	"github.com/bruhautomation/openigor/internal/audio"
	"github.com/bruhautomation/openigor/internal/ha"
	"github.com/bruhautomation/openigor/internal/hw"
	"github.com/bruhautomation/openigor/internal/ui"
)

// entities is what Home Assistant gets besides the settings.
func (g *igor) entities() error {
	d, name := g.dev, g.set.Str("device.name")
	web := 80
	if g.port != "" {
		web = portOf(g.port)
	}
	g.house.Info = esphome.Info{Name: g.id.Node, FriendlyName: name, MACAddress: g.id.MAC, Manufacturer: "OpenIgor", Model: d.Maker + " " + d.Model,
		Version: Version, SuggestedArea: g.set.Str("device.room"), ProjectName: "OpenIgor." + d.ID, WebserverPort: uint16(web)}
	if d.Bluetooth != nil && g.set.Is("bluetooth.lend") {
		g.house.Info.BluetoothFeatures = ha.RadioCan
	}
	if g.ears != nil {
		// Replies come as addresses, not as sound over the line: those the mixer fetches itself.
		g.house.Info.VoiceFeatures = esphome.FeatureVoiceAssistant | esphome.FeatureAPIAudio | esphome.FeatureTimers | esphome.FeatureAnnounce | esphome.FeatureStartConversation
	}
	var ents []esphome.Entity
	base := func(id, name, icon string, c ...esphome.EntityCategory) esphome.Base {
		var cat esphome.EntityCategory
		if len(c) > 0 {
			cat = c[0]
		}
		return esphome.Base{ObjectID: id, Name: name, Icon: icon, Category: cat}
	}
	diag := esphome.CategoryDiagnostic
	text := func(id, name, icon string, c ...esphome.EntityCategory) {
		g.say[id] = &esphome.TextSensor{Base: base(id, name, icon, c...)}
		ents = append(ents, g.say[id])
	}
	num := func(id, name, icon, unit, class string, dec int32, c ...esphome.EntityCategory) {
		g.num[id] = &esphome.Sensor{Base: base(id, name, icon, c...), Unit: unit, DeviceClass: class, StateClass: esphome.StateClassMeasurement, Decimals: dec}
		ents = append(ents, g.num[id])
	}
	button := func(id, name, icon string, f func(), c ...esphome.EntityCategory) {
		ents = append(ents, &esphome.Button{Base: base(id, name, icon, c...), OnPress: f})
	}
	text("ip_address", "IP address", "mdi:ip-network", diag)
	text("settings_code", "Settings code", "mdi:key-variant", diag)
	g.say["settings_code"].Set(g.web.Code())
	num("wifi_signal", "Wifi signal", "mdi:wifi", "dBm", "signal_strength", 0, diag)
	num("processor_temperature", "Processor temperature", "mdi:thermometer", "°C", "temperature", 0, diag)
	button("restart", "Restart", "mdi:restart", g.restart, esphome.CategoryConfig)
	ents = append(ents, g.updateEntity(&esphome.Update{Base: base("firmware", "Firmware", "mdi:package-up", esphome.CategoryConfig)}))

	text("last_heard", "Last heard", "mdi:ear-hearing")
	text("last_reply", "Last reply", "mdi:message-text")
	num("timers", "Timers", "mdi:timer-outline", "", "", 0)
	text("next_timer", "Next timer", "mdi:timer-sand")
	g.num["timers"].Set(0)
	g.say["next_timer"].Set("None")
	if d.Light != nil {
		num("lux", "Lux", "mdi:brightness-5", "lx", "illuminance", 0)
	}
	if d.Jack != nil {
		g.jack = &esphome.BinarySensor{Base: base("headphone_jack", "Headphone jack", "mdi:headphones"), DeviceClass: "plug"}
		g.jack.Set(d.Jack())
		ents = append(ents, g.jack)
	}
	if d.Near != nil {
		num("proximity", "Proximity", "mdi:hand-wave-outline", "", "", 0)
		g.near = &esphome.BinarySensor{Base: base("something_close", "Something close", "mdi:hand-wave"), DeviceClass: "occupancy"}
		g.near.Set(false)
		ents = append(ents, g.near)
	}
	if d.Power != nil {
		num("battery", "Battery", "", "%", "battery", 0, diag)
		if b, err := d.Power.Battery(); err != nil || b.Volts > 0 { // Apple tells an app only how full it is
			num("battery_voltage", "Battery voltage", "", "V", "voltage", 2, diag)
			num("battery_temperature", "Battery temperature", "", "°C", "temperature", 0, diag)
		}
		if _, ok := d.Power.(hw.Keeper); ok {
			text("battery_status", "Battery status", "mdi:battery-heart-variant", diag)
		}
	}
	if g.mix != nil {
		g.volume = &esphome.Number{Base: base("volume", "Volume", "mdi:volume-high"), Min: 0, Max: 100, Step: 1, Unit: "%", OnCommand: func(v float32) { _ = g.set.Set("sound.level", float64(v)) }}
		g.player = &esphome.MediaPlayer{Base: base("speaker", "Speaker", "mdi:speaker"), SupportsPause: true, OnCommand: g.player_,
			Features: esphome.MediaPlayerFeatureVolumeSet | esphome.MediaPlayerFeatureVolumeStep | esphome.MediaPlayerFeatureVolumeMute | esphome.MediaPlayerFeaturePlayMedia |
				esphome.MediaPlayerFeaturePlay | esphome.MediaPlayerFeaturePause | esphome.MediaPlayerFeatureStop | esphome.MediaPlayerFeatureBrowseMedia | esphome.MediaPlayerFeatureAnnounce,
			SupportedFormats: []esphome.MediaFormat{{Format: "wav", SampleRate: 48000, Channels: 2, SampleBytes: 2}, {Format: "wav", SampleRate: 48000, Channels: 1, SampleBytes: 2, Announcement: true}}}
		v := float32(g.set.Num("sound.level"))
		g.volume.Set(v)
		g.player.SetVolume(v / 100)
		g.player.SetState(esphome.MediaPlayerIdle)
		ents = append(ents, g.volume, g.player)
		button("alarm_stop", "Stop alarm or timer", "mdi:alarm-off", g.quiet)
	}
	if g.ears != nil {
		button("talk", "Talk", "mdi:account-voice", g.ears.Talk)
		text("intercom", "Intercom", "mdi:deskphone")
		g.say["intercom"].Set("off")
		if err := g.house.Ents.AddActions(
			&esphome.Action{Name: "intercom", Description: "Calls another device: its name, its room, or everyone.", Args: []esphome.Arg{{Name: "to"}}, Run: func(c esphome.Call) (any, error) {
				go g.call("call", c.String("to"))
				return nil, nil
			}},
			&esphome.Action{Name: "intercom_end", Description: "Hangs up, or does not take the call.", Run: func(esphome.Call) (any, error) {
				go g.call("end", "")
				return nil, nil
			}}); err != nil {
			return err
		}
	}
	if g.shell != nil {
		g.screen = &esphome.Switch{Base: base("screen_power", "Screen power", "mdi:tablet-dashboard"), OnCommand: func(on bool) {
			g.post(func(s *ui.Shell) {
				if on {
					s.Wake()
				} else {
					s.Off()
				}
			})
		}}
		g.screen.Set(true)
		ents = append(ents, g.screen)
	}
	// Home Assistant knows one camera for a device: its own when it has one, or else its screen.
	if g.dev.Camera != nil {
		ents = append(ents, &esphome.Camera{Base: base("camera", "Camera", "mdi:camera"), Image: g.picture})
	} else if g.shell != nil {
		ents = append(ents, &esphome.Camera{Base: esphome.Base{ObjectID: "screen", Name: "Screen", Icon: "mdi:monitor", DisabledByDefault: true, Category: diag}, Image: func() ([]byte, error) {
			m := g.shell.Shot()
			if m == nil {
				return nil, errors.New("no picture")
			}
			var b bytes.Buffer
			err := jpeg.Encode(&b, m, &jpeg.Options{Quality: 85})
			return b.Bytes(), err
		}})
	}
	if g.shell != nil {
		button("slideshow_screensaver_show", "Show screensaver", "mdi:play-box", func() { g.post((*ui.Shell).Saver) })
		button("slideshow_screensaver_hide", "Hide screensaver", "mdi:close-box", func() { g.post((*ui.Shell).Wake) })
		err := g.house.Ents.AddActions(
			&esphome.Action{Name: "show_page", Description: "Turns the screen to a page: home, weather, calendar, room or settings.", Args: []esphome.Arg{{Name: "page"}}, Run: func(c esphome.Call) (any, error) {
				p := strings.ToLower(strings.TrimSpace(c.String("page")))
				g.post(func(s *ui.Shell) {
					if p == "settings" {
						s.OpenSettings("")
					} else {
						s.Show(p)
					}
				})
				return nil, nil
			}},
			&esphome.Action{Name: "show_message", Description: "Shows a short message on the screen.", Args: []esphome.Arg{{Name: "message"}}, Run: func(c esphome.Call) (any, error) {
				m := c.String("message")
				g.post(func(s *ui.Shell) { s.Wake(); s.Say("info", m) })
				g.chime("sound.note")
				return nil, nil
			}})
		if err != nil {
			return err
		}
	}
	if g.shell != nil || g.dev.Ring != nil {
		g.night = &esphome.Switch{Base: base("night_now", "Night now", "mdi:weather-night"), OnCommand: g.set.Nightfall}
		ents = append(ents, g.night)
	}
	if g.dev.Ring != nil {
		ents = append(ents, g.glow())
	}
	var presses []esphome.Entity
	g.events, presses = g.buttonEvents()
	ents = append(ents, presses...)
	if err := g.house.Ents.Add(ents...); err != nil {
		return err
	}
	return g.house.AddSettings()
}

// player_ is what Home Assistant asks of the speaker.
func (g *igor) player_(c esphome.MediaCommand) {
	if c.HasVolume {
		_ = g.set.Set("sound.level", float64(c.Volume)*100)
	}
	if c.HasMediaURL {
		if c.HasAnnouncement && c.Announcement {
			go g.announce(c.MediaURL)
		} else {
			go g.play(c.MediaURL)
		}
		return
	}
	if c.HasCommand {
		switch c.Command {
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_PLAY:
			go g.command("play")
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_PAUSE:
			go g.command("pause")
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_TOGGLE:
			g.mu.Lock()
			to := "pause"
			if g.music.paused {
				to = "play"
			}
			g.mu.Unlock()
			go g.command(to)
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_STOP:
			go g.command("stop")
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_MUTE:
			g.mute(true)
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_UNMUTE:
			g.mute(false)
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_VOLUME_UP:
			_ = g.set.Set("sound.level", g.set.Nudge(g.set.Num("sound.level"), 5, true))
		case api.MediaPlayerCommand_MEDIA_PLAYER_COMMAND_VOLUME_DOWN:
			_ = g.set.Set("sound.level", g.set.Nudge(g.set.Num("sound.level"), 5, false))
		}
	}
}

func (g *igor) announce(url string) {
	s, err := audio.Open(g.ctx, g.full(url))
	if err != nil {
		slog.Error("An announcement could not be played", "err", err)
		return
	}
	g.mix.Hush(true)
	g.mix.Speech(s, func(bool) { g.mix.Hush(false) })
}

func (g *igor) play(url string) {
	ctx, stop := context.WithCancel(g.ctx)
	g.mu.Lock()
	if g.music.stop != nil {
		g.music.stop()
	}
	g.music.n++
	n := g.music.n
	g.music.stop, g.music.paused = stop, false
	g.mu.Unlock()
	s, err := audio.Open(ctx, g.full(url))
	if err != nil {
		slog.Error("Music could not be played", "err", err)
		stop()
		return
	}
	g.mix.Pause(false)
	g.mix.Music(s, func(bool) {
		stop()
		g.mu.Lock()
		over := g.music.n == n
		g.mu.Unlock()
		if over {
			g.player.SetState(esphome.MediaPlayerIdle)
			g.post(func(u *ui.Shell) { u.Media = ui.Media{} })
			g.playing()
		}
	})
	g.player.SetState(esphome.MediaPlayerPlaying)
	g.post(func(u *ui.Shell) { u.Media = ui.Media{Playing: true} })
	g.title(n)
}

// title asks Home Assistant what it is that plays: the device itself is only given an address.
func (g *igor) title(n int) {
	for range 3 {
		time.Sleep(1500 * time.Millisecond)
		g.mu.Lock()
		same := g.music.n == n
		g.mu.Unlock()
		if !same {
			return
		}
		ctx, done := context.WithTimeout(g.ctx, 10*time.Second)
		t := g.line.Title(ctx, g.id.MAC)
		done()
		if t != "" {
			g.post(func(u *ui.Shell) {
				if u.Media.Playing || u.Media.Paused {
					u.Media.Title = t
				}
			})
			return
		}
	}
}

func (g *igor) command(what string) {
	if g.mix == nil || g.farther(what) {
		return
	}
	switch what {
	case "stop":
		g.mix.StopMusic()
		g.mix.Pause(false)
	case "pause", "play":
		on := what == "pause"
		if g.player.State() == esphome.MediaPlayerIdle {
			return
		}
		g.mix.Pause(on)
		g.mu.Lock()
		g.music.paused = on
		g.mu.Unlock()
		g.player.SetState(map[bool]esphome.MediaPlayerState{true: esphome.MediaPlayerPaused, false: esphome.MediaPlayerPlaying}[on])
		g.post(func(u *ui.Shell) { u.Media.Playing, u.Media.Paused = !on, on })
	}
}
