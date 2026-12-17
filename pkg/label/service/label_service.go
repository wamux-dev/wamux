package label_service

import (
	"context"
	"errors"
	"fmt"
	"github.com/wamux-dev/wamux/pkg/safemap"

	"github.com/polymorfa/hypermeow"
	"github.com/polymorfa/hypermeow/appstate"
	"github.com/polymorfa/hypermeow/proto/waSyncAction"
	instance_model "github.com/wamux-dev/wamux/pkg/instance/model"
	label_model "github.com/wamux-dev/wamux/pkg/label/model"
	label_repository "github.com/wamux-dev/wamux/pkg/label/repository"
	logger_wrapper "github.com/wamux-dev/wamux/pkg/logger"
	"github.com/wamux-dev/wamux/pkg/utils"
	whatsmeow_service "github.com/wamux-dev/wamux/pkg/whatsmeow/service"
	"google.golang.org/protobuf/proto"
)

type LabelService interface {
	ChatLabel(data *ChatLabelStruct, instance *instance_model.Instance) error
	MessageLabel(data *MessageLabelStruct, instance *instance_model.Instance) error
	EditLabel(data *EditLabelStruct, instance *instance_model.Instance) error
	ChatUnlabel(data *ChatLabelStruct, instance *instance_model.Instance) error
	MessageUnlabel(data *MessageLabelStruct, instance *instance_model.Instance) error
	GetLabels(instance *instance_model.Instance) ([]label_model.Label, error)
}

type labelService struct {
	clientPointer    *safemap.Map[*whatsmeow.Client]
	whatsmeowService whatsmeow_service.WhatsmeowService
	labelRepository  label_repository.LabelRepository
	loggerWrapper    *logger_wrapper.LoggerManager
}

type ChatLabelStruct struct {
	JID     string `json:"jid" example:"5511999999999@s.whatsapp.net"`
	LabelID string `json:"labelId" example:"1"`
}

type MessageLabelStruct struct {
	JID       string `json:"jid" example:"5511999999999@s.whatsapp.net"`
	LabelID   string `json:"labelId" example:"1"`
	MessageID string `json:"messageId" example:"3EB0A1B2C3D4E5F6A7B8C9"`
}

type EditLabelStruct struct {
	LabelID string `json:"labelId" example:"1"`
	Name    string `json:"name" example:"Cliente VIP"`
	Color   int    `json:"color" example:"1"`
	Deleted bool   `json:"deleted" example:"false"`
	// Type optionally sets the WhatsApp list/label type (0..17, e.g. 5 CUSTOM).
	Type *int `json:"type,omitempty" example:"5"`
	// IsActive optionally enables/disables a built-in list.
	IsActive *bool `json:"isActive,omitempty" example:"true"`
}

// labelListTypeMax is the highest LabelEditAction.ListType known to the
// pinned whatsmeow proto (MENTIONS_AND_REPLIES = 17).
const labelListTypeMax = int(waSyncAction.LabelEditAction_MENTIONS_AND_REPLIES)

// buildLabelEditPatch creates the app-state patch for an edit, optionally
// carrying the newer label type/isActive fields without breaking callers that
// only send name/color/deleted.
func buildLabelEditPatch(data *EditLabelStruct) (appstate.PatchInfo, error) {
	if data.Type != nil && (*data.Type < 0 || *data.Type > labelListTypeMax) {
		return appstate.PatchInfo{}, fmt.Errorf("invalid type %d: use a WhatsApp label list type between 0 and %d", *data.Type, labelListTypeMax)
	}
	patch := appstate.BuildLabelEdit(data.LabelID, data.Name, int32(data.Color), data.Deleted)
	if data.Type != nil || data.IsActive != nil {
		act := patch.Mutations[0].Value.LabelEditAction
		if data.Type != nil {
			t := waSyncAction.LabelEditAction_ListType(*data.Type)
			act.Type = t.Enum()
		}
		if data.IsActive != nil {
			act.IsActive = proto.Bool(*data.IsActive)
		}
	}
	return patch, nil
}

func (l *labelService) ensureClientConnected(instanceId string) (*whatsmeow.Client, error) {
	return whatsmeow_service.EnsureClientConnected(context.Background(), l.clientPointer, l.whatsmeowService, l.loggerWrapper, instanceId, nil)
}

func (l *labelService) ChatLabel(data *ChatLabelStruct, instance *instance_model.Instance) error {
	client, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	jid, ok := utils.ParseJID(data.JID)
	if !ok {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error parse community jid", instance.Id)
		return errors.New("error parse community jid")
	}

	err = client.SendAppState(context.Background(), appstate.BuildLabelChat(
		jid,
		data.LabelID,
		true,
	))
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error label chat: %v", instance.Id, err)
		return err
	}

	return nil
}

func (l *labelService) MessageLabel(data *MessageLabelStruct, instance *instance_model.Instance) error {
	client, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	jid, ok := utils.ParseJID(data.JID)
	if !ok {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error parse community jid", instance.Id)
		return errors.New("error parse community jid")
	}

	err = client.SendAppState(context.Background(), appstate.BuildLabelMessage(
		jid,
		data.LabelID,
		data.MessageID,
		true,
	))
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error label message: %v", instance.Id, err)
		return err
	}

	return nil
}

func (l *labelService) EditLabel(data *EditLabelStruct, instance *instance_model.Instance) error {
	client, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	patch, err := buildLabelEditPatch(data)
	if err != nil {
		return err
	}
	err = client.SendAppState(context.Background(), patch)
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error label message: %v", instance.Id, err)
		return err
	}

	return nil
}

func (l *labelService) ChatUnlabel(data *ChatLabelStruct, instance *instance_model.Instance) error {
	client, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	jid, ok := utils.ParseJID(data.JID)
	if !ok {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error parse community jid", instance.Id)
		return errors.New("error parse community jid")
	}

	err = client.SendAppState(context.Background(), appstate.BuildLabelChat(
		jid,
		data.LabelID,
		false,
	))
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error label chat: %v", instance.Id, err)
		return err
	}

	return nil
}

func (l *labelService) MessageUnlabel(data *MessageLabelStruct, instance *instance_model.Instance) error {
	client, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return err
	}

	jid, ok := utils.ParseJID(data.JID)
	if !ok {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error parse community jid", instance.Id)
		return errors.New("error parse community jid")
	}

	err = client.SendAppState(context.Background(), appstate.BuildLabelMessage(
		jid,
		data.LabelID,
		data.MessageID,
		false,
	))
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error label message: %v", instance.Id, err)
		return err
	}

	return nil
}

func (l *labelService) GetLabels(instance *instance_model.Instance) ([]label_model.Label, error) {
	_, err := l.ensureClientConnected(instance.Id)
	if err != nil {
		return nil, err
	}

	labels, err := l.labelRepository.GetAllLabelsByInstanceID(instance.Id)
	if err != nil {
		l.loggerWrapper.GetLogger(instance.Id).LogError("[%s] error fetching labels from database: %v", instance.Id, err)
		return nil, err
	}

	return labels, nil
}

func NewLabelService(
	clientPointer *safemap.Map[*whatsmeow.Client],
	whatsmeowService whatsmeow_service.WhatsmeowService,
	labelRepository label_repository.LabelRepository,
	loggerWrapper *logger_wrapper.LoggerManager,
) LabelService {
	return &labelService{
		clientPointer:    clientPointer,
		whatsmeowService: whatsmeowService,
		labelRepository:  labelRepository,
		loggerWrapper:    loggerWrapper,
	}
}
