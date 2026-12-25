// Package assets 内嵌原生版使用的图片素材（与网页版 web/assets 同源的 PNG）。
package assets

import (
	"embed"
	"io/fs"
)

//go:embed parts/*.png topslot.png cover.png colette/*.png gm/*.png rf/*.png rfui/*.png chara/*.png r6/result/*.png r6/music/*.png r6/bg/*.png r6/menu/*.png r6/anim/*.json r6/se/*.ogg r6/bgm/*.ogg howto/*.png se/*.m4a se/shots/*.m4a voice/*.m4a fonts/*.ttf
var files embed.FS

// fonts/：v3.72 起把悠久 UI 使用的两款动态字体原样内嵌（非贴图，运行时交给 DirectWrite 私有字体集合）：
//   - WenYuanSerifSC-Bold.ttf（文渊宋体 Bold，15,238,244 B）：标题 / 曲名 / 难度 / 面板正文等宋体风格文字；
//   - JiangChengYuanTi-500W.ttf（江城圆体 500W，14,913,144 B）：底栏按钮 / 提示语 / 状态等圆体风格文字。
// 两款字体均来自 E:\000 app\RB_悠久\素材 原文件；assets/rfui 同时补入 gmvs_main_base_clean /
// gmvs_color_base_clean / gmvs_stamp_base_clean 与原版 grade_icon 红球，供 GMVS 去字底板 + 动态文字对齐。
func ReadFont(name string) ([]byte, error) { return fs.ReadFile(files, "fonts/"+name) }

// se/shots/（v3.35）：从 ReflecBeatNext v1.2.3 APK 的 assets/bundled_skins/rbplus_shots.rbskin
// （skin.json shotSets，33 套 × JUST/GREAT/GOOD/RIVAL = 132 个 m4a，1,968,404 B）原样解出：
// 96 BASEBALL BOMB CLAP DEFAULT1 DEFAULT2 DEFAULT3 ELECTRO1-6 FIGHT FIREWORKS HIT HOCKEY JAPAN
// JAPAN2 JINGLEBELL LATIN LIGHT PAWAPURO PERCUSSION PERCUSSION2 QRISPY SOTA STEEL SWORD
// TABLETENNIS TAMBOURINE TENNIS VOLLEYBALL；命名 shots/<set小写>_<judge小写>.m4a。
// 其中 default1_just 与既有 se/shot_just.m4a 字节一致（同为 SD_SHOT_DEFAULT1）。

// rf/：v3.27 起内嵌 6 代（REFLEC BEAT 悠久のリフレシア）官方素材：
// 「6代note参考用.7z」= gmobject.ifs 的 218 张 note/obj/ef/eff PNG；
// v3.28 再补 gmbg_00.ifs 的对局场地背景 gmbg_00.png（386×616）；
// v3.29 再补 gmexp_00 的 bomdef_00..31、gmparts 的 judge_*/combo/score/gauge 等 90 张，共 309 张；
// v3.30 再补 gmexp_00 exp1_bigbang 主命中特效 28 张（ef_a_00..10 / ef_b_00..13 / ef / eff_line_00 /
// fullcombo_eff_red），共 337 张；
// v3.33 再补 gmexp_effect.ifs 全套 99 张（exp_damage 14、exp_loop = bom_eff_ring_01/02 + bom_loop00..29 共 32、
// 全连/EXC 演出 ef_tone_00..27、exc_text_00..03、fullcombo_text_*、fullcombo_line_*、full_ef_*、onpu_*），共 448 张。
//
// rfui/：v3.45 起内嵌 6 代 graphics_rb6 余下与悠久模式相关的官方 UI 素材（ifstools 解包，726 张 / 7.72 MB）：
// gmframe_00..05（6 套选曲/结算框 76 张×6，前缀 gmframe0N_）、gmvs（VS 画面 256 张，前缀 gmvs_）、
// gmdemo（演示文本 3 张，前缀 gmdemo_）、extra_reflesia（Boss/额外曲 UI 7 张，前缀 extra_）、
// gmbg_00..02 的背景与曲绘占位（gmbg00_bg/gmbg01_bg/gmbg02_bg + gmbg_bg_cover）。
// v3.47：从 RecollectBeat 在线版（recollectbeat.pages.dev）补入 gmvs 缺失的 7 张贴图
// （color_base / color_base_cover / main_base / main_skip_bt_text / record_change_bt_00 /
// record_stone_info / stamp_base，沿用 +2px 边距），rfui 共 733 张。
// 至此 6 代对局素材 rf/（618 张）+ 相关 UI 素材 rfui/（733 张）全部入库；尚未接线到界面。
//
// chara/：v3.61 起内嵌 6 代官方角色卡头像 characard_s_000..085（86 张 × 162×232，5.39 MB），
// 来自原版 APK 解包的 assets/game/characard（已排除 998/999 的 EMPTY 占位卡）；用于演奏框体
// 下方 YOU/RIVAL 两个透明头像窗（官方 gmframe 场景 characard_s_you / characard_s_rival 槽位：
// 中心 (102,164) / (696,164)、贴图 162×232，经 140×90 窗口裁成头像）。

// r6/se/：v3.63 起内嵌悠久（6 代）原版 assets/audio/se 的 36 个官方 OGG 音效（1.70 MB，原样拷贝），
// 游戏模式（悠久皮肤）命中/长按/受伤/JR/通关失败/语音/窗口按钮全部走这套 6 代原声，不再用经典 m4a。
//
// r6/music/：v3.64 起从 RB_悠久/assets/music 原样补入选曲画面（MUSIC SELECT）全套 613 张 PNG
// （3.59 MB，含卡片/主面板/难度徽章/BPM 数字/好友卡框/排序与筛选条/信息条/等级跳转键等），
// 与原有的 r6/music main_* 子集合并，供选曲界面按 768×1360 原版布局绘制。
// v3.65：再从 RecollectBeat 在线模式 skin/ui 补入 19 张缺失贴图（mj_none/mjs_none 缺省曲绘、
// select_close_bt、clear_star、result_* 等），r6/music 共 632 张。
//
// r6/bgm/：v3.71 补齐 6 代原版全部 4 首 BGM（RB_悠久/assets/audio/bgm 原样拷贝）：
// sys_bgm_music_select（选曲循环）、sys_bgm_ready（GMVS 准备画面循环，202 KB）、
// sys_bgm_opening（标题/开场，550 KB）、sys_bgm_mode_select（模式选择，704 KB）。
// 当前界面直接进入选曲，因此运行期预解码 select/ready 两首，opening/mode_select 仅入库备后续界面。
// 选曲画面同时播放 .rb 包内 pre 条目的 M4A 预览与 36 个 r6/se 官方音效。
//
// Read 读取内嵌素材，name 形如 "parts/note_red.png" 或 "topslot.png"。
func Read(name string) ([]byte, error) {
	return fs.ReadFile(files, name)
}

// Names 返回全部内嵌素材路径。
func Names() []string {
	var out []string
	_ = fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	return out
}
