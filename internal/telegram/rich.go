package telegram

import (
	"strconv"
	"strings"

	"github.com/rs/zerolog/log"
	"gopkg.in/telebot.v4"
)

// richMaxDepth matches the Bot API nesting limit. Past it we stop rather than
// blow the stack on a hostile payload.
const richMaxDepth = 16

// admitRichText copies readable text out of a Bot API 10.1 rich message onto
// Message.Text. Those updates have no text field, and telebot drops them
// before OnText. Media updates are left alone: their handlers already read
// captions. Always returns true so the poller does not drop the update.
func admitRichText(u *telebot.Update) bool {
	if u == nil || u.Message == nil {
		return true
	}
	msg := u.Message
	if msg.Text != "" || msg.RichMessage == nil || isMedia(msg) {
		return true
	}

	text := richPlain(msg.RichMessage)
	if text == "" {
		log.Warn().Int("msg", msg.ID).Int("blocks", len(msg.RichMessage.Blocks)).Msg("rich message has no readable text")
		return true
	}
	msg.Text = text
	return true
}

func isMedia(msg *telebot.Message) bool {
	return msg.Photo != nil || msg.Voice != nil || msg.Audio != nil || msg.Animation != nil ||
		msg.Document != nil || msg.Sticker != nil || msg.Video != nil || msg.VideoNote != nil
}

func richPlain(rm *telebot.RichMessage) string {
	if rm == nil {
		return ""
	}
	var b strings.Builder
	writeBlocks(&b, rm.Blocks, 0)
	return strings.TrimSpace(b.String())
}

func writeBlocks(b *strings.Builder, blocks []telebot.RichBlock, depth int) {
	if depth > richMaxDepth {
		return
	}
	for i := range blocks {
		writeBlock(b, &blocks[i], depth)
	}
}

func writeBlock(b *strings.Builder, block *telebot.RichBlock, depth int) {
	switch block.Type {
	case telebot.RichBlockList:
		writeList(b, block, depth)
		return
	case telebot.RichBlockTable:
		writeTable(b, block)
		return
	case telebot.RichBlockDivider, telebot.RichBlockAnchor:
		return
	}

	writeLine(b, richString(block.Text))
	writeLine(b, block.Expression)
	writeLine(b, richString(block.Summary))
	writeBlocks(b, block.Blocks, depth+1)
	if len(block.Items) > 0 {
		writeList(b, block, depth)
	}
	if block.Caption != nil {
		writeLine(b, richString(&block.Caption.Text))
		writeLine(b, richString(block.Caption.Credit))
	}
	writeLine(b, richString(block.TableCaption))
	writeLine(b, richString(block.Credit))
}

func writeList(b *strings.Builder, block *telebot.RichBlock, depth int) {
	for i := range block.Items {
		item := &block.Items[i]
		var itemText strings.Builder
		writeBlocks(&itemText, item.Blocks, depth+1)
		body := strings.TrimSpace(itemText.String())
		if body == "" {
			continue
		}
		label := itemLabel(item)
		lines := strings.Split(body, "\n")
		writeLine(b, label+" "+lines[0])
		for _, line := range lines[1:] {
			b.WriteString("  ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
}

func itemLabel(item *telebot.RichBlockListItem) string {
	if item.HasCheckbox {
		if item.IsChecked {
			return "[x]"
		}
		return "[ ]"
	}
	if item.Label != "" {
		return item.Label
	}
	if item.Value != 0 {
		return strconv.Itoa(item.Value) + "."
	}
	return "-"
}

func writeTable(b *strings.Builder, block *telebot.RichBlock) {
	for _, row := range block.Cells {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = strings.TrimSpace(richString(cell.Text))
		}
		writeLine(b, strings.Join(cells, " | "))
	}
	writeLine(b, richString(block.TableCaption))
}

func writeLine(b *strings.Builder, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	b.WriteString(text)
	b.WriteByte('\n')
}

func richString(r *telebot.RichText) string {
	if r == nil {
		return ""
	}
	return flattenRich(r, 0)
}

func flattenRich(r *telebot.RichText, depth int) string {
	if r == nil || depth > richMaxDepth {
		return ""
	}
	switch r.Kind {
	case telebot.RichTextPlain:
		return r.Plain
	case telebot.RichTextArray:
		var b strings.Builder
		for i := range r.Parts {
			b.WriteString(flattenRich(&r.Parts[i], depth+1))
		}
		return b.String()
	default:
		return flattenRichEntity(r, depth)
	}
}

func flattenRichEntity(r *telebot.RichText, depth int) string {
	switch r.Type {
	case telebot.RichCustomEmoji:
		if r.AlternativeText != "" {
			return r.AlternativeText
		}
	case telebot.RichMathematicalExpression:
		if r.Expression != "" {
			return r.Expression
		}
	case telebot.RichAnchor:
		return ""
	}

	inner := ""
	if r.Text != nil {
		inner = flattenRich(r.Text, depth+1)
	}
	switch r.Type {
	case telebot.RichURL:
		return withTarget(inner, r.URL)
	case telebot.RichEmailAddress:
		return withTarget(inner, r.EmailAddress)
	case telebot.RichPhoneNumber:
		return withTarget(inner, r.PhoneNumber)
	case telebot.RichBankCardNumber:
		return withTarget(inner, r.BankCardNumber)
	default:
		return inner
	}
}

func withTarget(text, target string) string {
	if target == "" || target == text {
		return text
	}
	if text == "" {
		return target
	}
	return text + " (" + target + ")"
}
