package telegram

import (
	"context"
	"fmt"
	"time"

	"github.com/rs/zerolog/log"
	"gopkg.in/telebot.v4"

	"github.com/kapitanov/gptbot/internal/llmprovider"
	"github.com/kapitanov/gptbot/internal/storage"
	"github.com/kapitanov/gptbot/internal/telegram/texts"
)

// Telegram is a telegram bot.
type Telegram struct {
	bot                   *telebot.Bot
	storage               *storage.Storage
	llm                   llmprovider.Provider
	accessChecker         AccessChecker
	enableReasoningOutput bool
}

// Options is a telegram bot options.
type Options struct {
	Token                 string               // Telegram bot token.
	LLM                   llmprovider.Provider // LLM client.
	AccessChecker         AccessChecker        // Access checker.
	Storage               *storage.Storage     // Storage.
	EnableReasoningOutput bool                 // Enable reasoning output from LLM.
}

// AccessChecker checks access to telegram chats.
type AccessChecker interface {
	// CheckAccess checks access to telegram chat and returns true if access is granted.
	CheckAccess(id int64, username string) bool
}

// New creates a new telegram bot.
func New(options Options) (*Telegram, error) {
	// admitRichText runs before telebot dispatch: Bot API 10.1 rich messages
	// have no text field, and telebot drops those updates before OnText.
	bot, err := telebot.NewBot(telebot.Settings{
		Token: options.Token,
		Poller: &telebot.MiddlewarePoller{
			Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
			Filter: admitRichText,
		},
	})
	if err != nil {
		return nil, err
	}

	log.Info().Int64("id", bot.Me.ID).Str("username", bot.Me.Username).Msg("connected to telegram")

	tg := &Telegram{
		bot:                   bot,
		accessChecker:         options.AccessChecker,
		llm:                   options.LLM,
		storage:               options.Storage,
		enableReasoningOutput: options.EnableReasoningOutput,
	}

	tg.setupHandlers()

	tg.bot.SetCommands([]telebot.Command{
		{Text: "clear", Description: "Clear the conversation"},
		{Text: "model", Description: "Select the model for the conversation"},
	})

	return tg, nil
}

// Run runs telegram bot in foreground until context is canceled.
func (tg *Telegram) Run(ctx context.Context) {
	go tg.bot.Start()
	defer tg.bot.Stop()

	<-ctx.Done()
}

// Close shuts telegram bot down.
func (tg *Telegram) Close() {
	_, err := tg.bot.Close()
	if err != nil {
		log.Error().Err(err).Msg("failed to close telegram bot")
	}
}

func (tg *Telegram) hasAccess(msg *telebot.Message) bool {
	if msg.Sender.ID == tg.bot.Me.ID {
		return true
	}

	if tg.accessChecker.CheckAccess(msg.Sender.ID, msg.Sender.Username) {
		return true
	}

	log.Error().Str("username", msg.Sender.Username).Msg("access denied")

	_, err := tg.bot.Reply(msg, texts.AccessDenied)
	if err != nil {
		log.Error().Err(err).Str("username", msg.Sender.Username).Int("msg", msg.ID).Msg("failed to send access denied message")
	}
	return false
}

func getConversationID(msg *telebot.Message) string {
	return fmt.Sprintf("u%d", msg.Chat.ID)
}
