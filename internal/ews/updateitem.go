package ews

// UpdateItem — единственная запись в почте: отметка письма прочитанным
// (docs/EWS-REFERENCE.md §12). Ставится только message:IsRead; других
// SetItemField в mailcat нет (AGENTS.md, правило 1).

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
)

// MarkRead ставит message:IsRead=true и возвращает новый ChangeKey письма из
// ответа (§12): со старым ключом следующая запись получит ошибку устаревшей
// версии. Пустой ChangeKey недопустим — сервер ответит ErrorChangeKeyRequired.
func (c *Client) MarkRead(ctx context.Context, itemID, changeKey string) (string, error) {
	if itemID == "" || changeKey == "" {
		return "", errors.New("отметка прочитанным: нужны ItemId и ChangeKey")
	}
	var resp updateItemResponse
	if err := c.Do(ctx, newUpdateItemRequest(itemID, changeKey), &resp); err != nil {
		return "", fmt.Errorf("отметка прочитанным: %w", err)
	}
	newKey, err := resp.result()
	if err != nil {
		return "", fmt.Errorf("отметка прочитанным: %w", err)
	}
	return newKey, nil
}

// newUpdateItemRequest строит запрос по шаблону EWS-REFERENCE.md §12.
func newUpdateItemRequest(itemID, changeKey string) *updateItemRequest {
	r := &updateItemRequest{
		ConflictResolution: "AutoResolve",
		MessageDisposition: "SaveOnly",
	}
	r.ItemChanges.ItemChange.ItemID = xmlItemIDRequest{ID: itemID, ChangeKey: changeKey}
	r.ItemChanges.ItemChange.Updates.SetItemField.FieldURI = fieldURIRequest{FieldURI: "message:IsRead"}
	r.ItemChanges.ItemChange.Updates.SetItemField.Message.IsRead = true
	return r
}

// updateItemRequest — m:UpdateItem; вложенное — t:, как в шаблоне §12.
type updateItemRequest struct {
	XMLName            xml.Name `xml:"http://schemas.microsoft.com/exchange/services/2006/messages UpdateItem"`
	ConflictResolution string   `xml:"ConflictResolution,attr"`
	MessageDisposition string   `xml:"MessageDisposition,attr"`
	ItemChanges        struct {
		XMLName    xml.Name `xml:"http://schemas.microsoft.com/exchange/services/2006/messages ItemChanges"`
		ItemChange struct {
			ItemID  xmlItemIDRequest `xml:"http://schemas.microsoft.com/exchange/services/2006/types ItemId"`
			Updates struct {
				SetItemField struct {
					FieldURI fieldURIRequest `xml:"http://schemas.microsoft.com/exchange/services/2006/types FieldURI"`
					Message  struct {
						IsRead bool `xml:"http://schemas.microsoft.com/exchange/services/2006/types IsRead"`
					} `xml:"http://schemas.microsoft.com/exchange/services/2006/types Message"`
				} `xml:"http://schemas.microsoft.com/exchange/services/2006/types SetItemField"`
			} `xml:"http://schemas.microsoft.com/exchange/services/2006/types Updates"`
		} `xml:"http://schemas.microsoft.com/exchange/services/2006/types ItemChange"`
	} `xml:"ItemChanges"`
}

// updateItemResponse — m:UpdateItemResponse (разбор по локальным именам,
// soap.go). Элемента Items при ошибке нет.
type updateItemResponse struct {
	XMLName          xml.Name `xml:"UpdateItemResponse"`
	ResponseMessages struct {
		UpdateItemResponseMessage struct {
			responseHeader
			Items struct {
				Message []struct {
					ItemID xmlItemIDResponse `xml:"ItemId"`
				} `xml:"Message"`
			} `xml:"Items"`
		} `xml:"UpdateItemResponseMessage"`
	} `xml:"ResponseMessages"`
}

// xmlItemIDResponse — t:ItemId ответа: Id прежний, ChangeKey новый.
type xmlItemIDResponse struct {
	ID        string `xml:"Id,attr"`
	ChangeKey string `xml:"ChangeKey,attr"`
}

// result проверяет ResponseClass и возвращает новый ChangeKey. Пустой ключ —
// ошибка: caller остался бы со старым и следующая запись гарантированно
// получила бы ErrorChangeKeyRequiredForWriteOperations (§9).
func (r *updateItemResponse) result() (string, error) {
	msg := &r.ResponseMessages.UpdateItemResponseMessage
	if err := msg.err(); err != nil {
		return "", err
	}
	if len(msg.Items.Message) == 0 || msg.Items.Message[0].ItemID.ChangeKey == "" {
		return "", errors.New("в ответе UpdateItem нет нового ChangeKey")
	}
	return msg.Items.Message[0].ItemID.ChangeKey, nil
}
