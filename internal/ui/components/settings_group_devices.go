package components

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// 「设备与通话」分组的扩展设置 key（docs/033 第⑥节、docs/034 命名规范）。
const (
	keyDevicesOutput       = "devices_output"
	keyDevicesInput        = "devices_input"
	keyDevicesSameForCalls = "devices_same_for_calls"
	keyDevicesCallOutput   = "devices_call_output"
	keyDevicesCallInput    = "devices_call_input"
	keyDevicesCamera       = "devices_camera"
	keyDevicesAcceptCalls  = "devices_accept_calls"
	keyDevicesOpenSysAudio = "devices_open_system_audio"
)

// deviceSelectRow 渲染「设备与通话」分组内的设备选择条目（选项多 → Select）。
func deviceSelectRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug, def string, options []string) {
	labels := make([]settingsChoiceOption, 0, len(options))
	for _, name := range options {
		labels = append(labels, settingsChoiceOption{Value: name, Label: name})
	}
	settingsChoiceRowWithDefault(c, settingsNav(p), p, key, "devices-item-"+slug,
		title, subtitle, def, labels)
}

// deviceSwitchRow 渲染「设备与通话」分组内的开关条目，Label 统一用 devices- 前缀定位。
func deviceSwitchRow(c *ui.Context, p SettingGroupProps, key, title, subtitle, slug string, def bool) {
	value := groupBool(p, key, def)
	SettingItem(c, SettingItemProps{
		Title: title, Subtitle: subtitle, Label: "devices-item-" + slug,
		Control: func(c *ui.Context) {
			if ui.Switch(c, &value).Label("devices-switch-" + slug).Changed() {
				p.Set(key, strconv.FormatBool(value))
			}
		},
	})
}

// DevicesGroupSection 渲染「设备与通话」分组（docs/033 第⑥节）。
// 全部为应用级本地设置，通过 SettingGroupProps 读写 SQLite 扩展项。
// 设备列表由上层按平台注入可用名称，这里只负责渲染与回写所选值。
func DevicesGroupSection(c *ui.Context, p SettingGroupProps) {
	// 设备候选列表：默认包含系统默认项，上层的真实设备名可经 Values 注入。
	// 不读取任何用户数据，仅使用占位名称。
	outputOptions := []string{"系统默认", "扬声器", "耳机", "HDMI 输出"}
	inputOptions := []string{"系统默认", "内置麦克风", "外接麦克风"}
	cameraOptions := []string{"系统默认", "内置摄像头", "外接摄像头"}

	// 输出与输入。
	settingsSectionHeader(c, "音频设备")
	settingsCard(c, func() {
		deviceSelectRow(c, p, keyDevicesOutput, "输出设备",
			"选择声音播放设备", "output", outputOptions[0], outputOptions)
		settingsCardDivider(c, 142)
		deviceSelectRow(c, p, keyDevicesInput, "输入设备",
			"选择录音设备", "input", inputOptions[0], inputOptions)
	})

	// 通话设备复用：关闭「相同设备」后可单独选择通话扬声器 / 麦克风。
	settingsSectionHeader(c, "通话设备")
	settingsCard(c, func() {
		same := groupBool(p, keyDevicesSameForCalls, true)
		SettingItem(c, SettingItemProps{
			Title: "通话使用相同设备", Subtitle: "通话与消息共用音频设备",
			Label: "devices-item-same-for-calls",
			Control: func(c *ui.Context) {
				if ui.Switch(c, &same).Label("devices-switch-same-for-calls").Changed() {
					p.Set(keyDevicesSameForCalls, strconv.FormatBool(same))
				}
			},
		})
		if !same {
			settingsCardDivider(c, 142)
			deviceSelectRow(c, p, keyDevicesCallOutput, "通话扬声器",
				"通话时使用的播放设备", "call-output", outputOptions[0], outputOptions)
			settingsCardDivider(c, 142)
			deviceSelectRow(c, p, keyDevicesCallInput, "通话麦克风",
				"通话时使用的录音设备", "call-input", inputOptions[0], inputOptions)
		}
	})

	// 摄像头。
	settingsSectionHeader(c, "摄像头")
	settingsCard(c, func() {
		deviceSelectRow(c, p, keyDevicesCamera, "摄像头",
			"选择视频通话摄像头", "camera", cameraOptions[0], cameraOptions)
	})

	// 其他：在本设备接听通话、打开系统音频设置。
	settingsSectionHeader(c, "其他")
	settingsCard(c, func() {
		deviceSwitchRow(c, p, keyDevicesAcceptCalls, "在本设备接听通话",
			"来电时在本机接听", "accept-calls", true)
		settingsCardDivider(c, 142)
		SettingItem(c, SettingItemProps{
			Title: "打开系统音频设置", Subtitle: "前往系统声音控制面板",
			Label: "devices-open-audio", Trailing: "›",
			OnClick: func() {
				if p.OnOpenAudioSettings != nil {
					p.OnOpenAudioSettings()
				}
			},
		})
	})

	HintSetting(c, "设备选择仅影响本机通话，不会同步到云端。")
}
