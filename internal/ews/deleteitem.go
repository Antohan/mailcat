package ews

// DeleteItem — вторая и последняя запись в почте: письмо уезжает в
// «Удалённые» (docs/EWS-REFERENCE.md §13). DeleteType не параметризуется:
// HardDelete и SoftDelete в mailcat не существуют (AGENTS.md, правило 1).

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
)

// DeleteMessage удаляет письмо в «Удалённые» (MoveToDeletedItems). ChangeKey
// по §13 не обязателен — передаётся последний известный; пустой не
// сериализуется (xmlItemIDRequest, omitempty).
func (c *Client) DeleteMessage(ctx context.Context, itemID, changeKey string) error {
	if itemID == "" {
		return errors.New("удаление: нужен ItemId")
	}
	var resp deleteItemResponse
	if err := c.Do(ctx, newDeleteItemRequest(itemID, changeKey), &resp); err != nil {
		return fmt.Errorf("удаление: %w", err)
	}
	if err := resp.result(); err != nil {
		return fmt.Errorf("удаление: %w", err)
	}
	return nil
}

// newDeleteItemRequest строит запрос по шаблону EWS-REFERENCE.md §13:
// единственный атрибут DeleteType, элемента Items в ответе нет.
func newDeleteItemRequest(itemID, changeKey string) *deleteItemRequest {
	r := &deleteItemRequest{DeleteType: "MoveToDeletedItems"}
	r.ItemIDs.ItemID = xmlItemIDRequest{ID: itemID, ChangeKey: changeKey}
	return r
}

// deleteItemRequest — m:DeleteItem; вложенное — t:, как в шаблоне §13.
type deleteItemRequest struct {
	XMLName    xml.Name `xml:"http://schemas.microsoft.com/exchange/services/2006/messages DeleteItem"`
	DeleteType string   `xml:"DeleteType,attr"`
	ItemIDs    struct {
		XMLName xml.Name         `xml:"http://schemas.microsoft.com/exchange/services/2006/messages ItemIds"`
		ItemID  xmlItemIDRequest `xml:"http://schemas.microsoft.com/exchange/services/2006/types ItemId"`
	} `xml:"ItemIds"`
}

// deleteItemResponse — m:DeleteItemResponse (разбор по локальным именам,
// soap.go). Элемента Items нет: успех — только ResponseClass.
type deleteItemResponse struct {
	XMLName          xml.Name `xml:"DeleteItemResponse"`
	ResponseMessages struct {
		DeleteItemResponseMessage struct {
			responseHeader
		} `xml:"DeleteItemResponseMessage"`
	} `xml:"ResponseMessages"`
}

// result превращает ResponseClass="Error" в *ResponseError.
func (r *deleteItemResponse) result() error {
	return r.ResponseMessages.DeleteItemResponseMessage.err()
}
