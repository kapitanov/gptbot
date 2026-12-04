package telegram

import (
	"encoding/json"
	"testing"

	"gopkg.in/telebot.v4"
)

const richUpdateJSON = `{
  "update_id": 1,
  "message": {
    "message_id": 7,
    "date": 1710000000,
    "chat": {"id": 42, "type": "private"},
    "from": {"id": 42, "is_bot": false, "first_name": "A"},
    "rich_message": {
      "blocks": [
        {"type": "heading", "size": 1, "text": "Title"},
        {"type": "paragraph", "text": [
          "See ",
          {"type": "url", "text": "docs", "url": "https://t.me/docs"},
          " ",
          {"type": "custom_emoji", "custom_emoji_id": "1", "alternative_text": "👍"},
          " ",
          {"type": "mathematical_expression", "expression": "x^2"},
          "."
        ]},
        {"type": "list", "items": [
          {"label": "-", "blocks": [
            {"type": "paragraph", "text": "parent"},
            {"type": "list", "items": [
              {"label": "-", "blocks": [{"type": "paragraph", "text": "child"}]}
            ]}
          ]},
          {"label": "2.", "has_checkbox": true, "is_checked": true, "blocks": [
            {"type": "paragraph", "text": "two"}
          ]}
        ]},
        {"type": "blockquote", "credit": "Author", "blocks": [
          {"type": "paragraph", "text": "quoted"}
        ]},
        {"type": "expandable_blockquote", "blocks": [
          {"type": "paragraph", "text": "hidden quote"}
        ]},
        {"type": "table", "caption": "cap", "cells": [
          [{"text": "H1", "is_header": true}, {"text": "H2", "is_header": true}],
          [{"text": "a"}, {"text": "b"}]
        ]},
        {"type": "mathematical_expression", "expression": "E = mc^2"},
        {"type": "details", "summary": "More", "blocks": [
          {"type": "paragraph", "text": "detail"}
        ]},
        {"type": "pre", "language": "go", "text": "fmt.Println(1)"},
        {"type": "document", "caption": {"text": "file"}},
        {"type": "divider"},
        {"type": "anchor", "name": "top"},
        {"type": "buttons", "buttons": [{"text": "Go"}]}
      ]
    }
  }
}`

const wantRichText = `Title
See docs (https://t.me/docs) 👍 x^2.
- parent
  - child
[x] two
quoted
Author
hidden quote
H1 | H2
a | b
cap
E = mc^2
More
detail
fmt.Println(1)
file`

func TestAdmitRichTextReachesOnText(t *testing.T) {
	bot, err := telebot.NewBot(telebot.Settings{Offline: true, Synchronous: true})
	if err != nil {
		t.Fatalf("new bot: %v", err)
	}

	var got string
	var photos int
	bot.Handle(telebot.OnText, func(c telebot.Context) error {
		got = c.Message().Text
		return nil
	})
	bot.Handle(telebot.OnPhoto, func(c telebot.Context) error {
		photos++
		return nil
	})

	upd := mustRichUpdate(t)
	if upd.Message.Text != "" {
		t.Fatal("fixture must arrive without text")
	}
	if !admitRichText(&upd) {
		t.Fatal("admitRichText dropped the update")
	}
	bot.ProcessUpdate(upd)
	if got != wantRichText {
		t.Fatalf("OnText got:\n%s\nwant:\n%s", got, wantRichText)
	}

	t.Run("plain text wins", func(t *testing.T) {
		plain := telebot.Update{Message: &telebot.Message{
			Text:        "keep",
			RichMessage: upd.Message.RichMessage,
		}}
		admitRichText(&plain)
		if plain.Message.Text != "keep" {
			t.Fatalf("text = %q, want keep", plain.Message.Text)
		}
	})

	t.Run("photo stays on photo handler", func(t *testing.T) {
		photo := telebot.Update{Message: &telebot.Message{
			Photo:       &telebot.Photo{},
			Caption:     "shot",
			RichMessage: upd.Message.RichMessage,
		}}
		admitRichText(&photo)
		if photo.Message.Text != "" {
			t.Fatalf("photo text = %q, want empty", photo.Message.Text)
		}
		before := got
		bot.ProcessUpdate(photo)
		if photos != 1 {
			t.Fatalf("OnPhoto calls = %d, want 1", photos)
		}
		if got != before {
			t.Fatal("photo update reached OnText")
		}
	})

	t.Run("decoration only", func(t *testing.T) {
		empty := telebot.Update{Message: &telebot.Message{
			ID: 9,
			RichMessage: &telebot.RichMessage{Blocks: []telebot.RichBlock{
				{Type: telebot.RichBlockDivider},
				{Type: telebot.RichBlockAnchor, Name: "x"},
			}},
		}}
		admitRichText(&empty)
		if empty.Message.Text != "" {
			t.Fatalf("text = %q, want empty", empty.Message.Text)
		}
	})
}

func mustRichUpdate(t *testing.T) telebot.Update {
	t.Helper()
	var upd telebot.Update
	if err := json.Unmarshal([]byte(richUpdateJSON), &upd); err != nil {
		t.Fatalf("unmarshal rich update: %v", err)
	}
	if upd.Message == nil || upd.Message.RichMessage == nil {
		t.Fatal("rich_message was not decoded")
	}
	return upd
}
