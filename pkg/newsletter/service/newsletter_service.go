package newsletter_service

import (
	"context"
	"github.com/felipeestevanatto/wamux/pkg/safemap"

	instance_model "github.com/felipeestevanatto/wamux/pkg/instance/model"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"
	whatsmeow_service "github.com/felipeestevanatto/wamux/pkg/whatsmeow/service"
	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/types"
)

type NewsletterService interface {
	CreateNewsletter(ctx context.Context, data *CreateNewsletterStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error)
	ListNewsletter(ctx context.Context, instance *instance_model.Instance) ([]*types.NewsletterMetadata, error)
	GetNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error)
	GetNewsletterInvite(ctx context.Context, data *GetNewsletterInviteStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error)
	SubscribeNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error
	FollowNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error
	LeaveNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error
	MuteNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error
	UnmuteNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error
	GetNewsletterMessages(ctx context.Context, data *GetNewsletterMessagesStruct, instance *instance_model.Instance) ([]*types.NewsletterMessage, error)
}

type newsletterService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	loggerWrapper    *logger_wrapper.LoggerManager
}

type CreateNewsletterStruct struct {
	Name        string `json:"name" example:"Novidades da Loja"`
	Description string `json:"description" example:"Ofertas e lancamentos"`
}

type GetNewsletterStruct struct {
	JID types.JID `json:"jid"`
}

type GetNewsletterInviteStruct struct {
	Key string `json:"key" example:"AbCdEfGhIjKlMnOpQrStUv"`
}

type GetNewsletterMessagesStruct struct {
	JID      types.JID `json:"jid"`
	Count    int       `json:"count" example:"20"`
	BeforeID int       `json:"before_id" example:"0"`
}

func (n *newsletterService) ensureClientConnected(ctx context.Context, instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(ctx, n.clientPointer, n.whatsmeowService, n.loggerWrapper, instanceId, nil)
}

func (n *newsletterService) CreateNewsletter(ctx context.Context, data *CreateNewsletterStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error) {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	newsletter, err := client.CreateNewsletter(ctx, whatsmeow.CreateNewsletterParams{
		Name:        data.Name,
		Description: data.Description,
	})
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error create newsletter: %v", instance.Id, err)
		return nil, err
	}

	return newsletter, nil
}

func (n *newsletterService) ListNewsletter(ctx context.Context, instance *instance_model.Instance) ([]*types.NewsletterMetadata, error) {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	newsletters, err := client.GetSubscribedNewsletters(ctx)
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error list newsletters: %v", instance.Id, err)
		return nil, err
	}

	// For each newsletter, fetch full info to get subscribers_count
	fullNewsletters := make([]*types.NewsletterMetadata, 0, len(newsletters))
	for _, newsletter := range newsletters {
		fullInfo, err := client.GetNewsletterInfo(ctx, newsletter.ID)
		if err != nil {
			// If we can't get full info, use the basic one
			n.loggerWrapper.GetLogger(instance.Id).LogWarn("[%s] error getting full info for newsletter %s: %v", instance.Id, newsletter.ID.String(), err)
			fullNewsletters = append(fullNewsletters, newsletter)
			continue
		}
		fullNewsletters = append(fullNewsletters, fullInfo)
	}

	return fullNewsletters, nil
}

func (n *newsletterService) GetNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error) {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	newsletter, err := client.GetNewsletterInfo(ctx, data.JID)
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error list newsletter: %v", instance.Id, err)
		return nil, err
	}

	return newsletter, nil
}

func (n *newsletterService) GetNewsletterInvite(ctx context.Context, data *GetNewsletterInviteStruct, instance *instance_model.Instance) (*types.NewsletterMetadata, error) {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	newsletter, err := client.GetNewsletterInfoWithInvite(ctx, data.Key)
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error list newsletter: %v", instance.Id, err)
		return nil, err
	}

	return newsletter, nil
}

func (n *newsletterService) SubscribeNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return err
	}

	_, err = client.NewsletterSubscribeLiveUpdates(ctx, data.JID)
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error list newsletter: %v", instance.Id, err)
		return err
	}

	return nil
}

func (n *newsletterService) FollowNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return err
	}
	if err := client.FollowNewsletter(ctx, data.JID); err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error follow newsletter: %v", instance.Id, err)
		return err
	}
	return nil
}

func (n *newsletterService) LeaveNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return err
	}
	if err := client.UnfollowNewsletter(ctx, data.JID); err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error leave newsletter: %v", instance.Id, err)
		return err
	}
	return nil
}

func (n *newsletterService) MuteNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error {
	return n.toggleNewsletterMute(ctx, data, instance, true)
}

func (n *newsletterService) UnmuteNewsletter(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance) error {
	return n.toggleNewsletterMute(ctx, data, instance, false)
}

func (n *newsletterService) toggleNewsletterMute(ctx context.Context, data *GetNewsletterStruct, instance *instance_model.Instance, mute bool) error {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return err
	}
	if err := client.NewsletterToggleMute(ctx, data.JID, mute); err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error toggle newsletter mute (mute=%v): %v", instance.Id, mute, err)
		return err
	}
	return nil
}

func (n *newsletterService) GetNewsletterMessages(ctx context.Context, data *GetNewsletterMessagesStruct, instance *instance_model.Instance) ([]*types.NewsletterMessage, error) {
	client, err := n.ensureClientConnected(ctx, instance.Id)
	if err != nil {
		return nil, err
	}

	messages, err := client.GetNewsletterMessages(ctx, data.JID,
		&whatsmeow.GetNewsletterMessagesParams{
			Count: data.Count, Before: data.BeforeID,
		})
	if err != nil {
		n.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error list newsletter: %v", instance.Id, err)
		return nil, err
	}

	return messages, nil
}

func NewNewsletterService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	loggerWrapper *logger_wrapper.LoggerManager,
) NewsletterService {
	return &newsletterService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		loggerWrapper:    loggerWrapper,
	}
}
