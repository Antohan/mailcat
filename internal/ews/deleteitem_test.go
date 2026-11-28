package ews

// Тесты DeleteItem (docs/EWS-REFERENCE.md §13): golden-запрос, разбор
// ответа без Items, ошибки с подсказками §9.

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

// TestDeleteItemRequestGolden: запрос структурно совпадает с эталоном
// testdata/deleteitem_request.xml.golden (шаблон §13).
func TestDeleteItemRequestGolden(t *testing.T) {
	data, err := xml.MarshalIndent(newDeleteItemRequest("AAMkAGI2THVSAAA=", "DwAAAB"), "", "  ")
	if err != nil {
		t.Fatalf("маршалинг запроса DeleteItem: %v", err)
	}
	assertXMLLike(t, "запрос DeleteItem", data, fixture(t, "deleteitem_request.xml.golden"))
}

// TestDeleteMessage: успешный ответ без Items; запрос без ItemId не уходит.
func TestDeleteMessage(t *testing.T) {
	mock := newEWSMock(t)
	client := newTestEWSClient(t, mock.Server)
	if err := client.DeleteMessage(context.Background(), "AAMkAGI2THVSAAA=", "DwAAAB"); err != nil {
		t.Fatalf("DeleteMessage: %v", err)
	}
	before := mock.requests.Load()
	if err := client.DeleteMessage(context.Background(), "", "DwAAAB"); err == nil {
		t.Fatal("без ItemId запрос не должен уходить")
	}
	if after := mock.requests.Load(); after != before {
		t.Errorf("запрос без ItemId дошёл до сервера: %d → %d", before, after)
	}
}

// TestDeleteMessageResponseError: устаревший ключ → *ResponseError с подсказкой
// «обновите список» (EWS-REFERENCE.md §9).
func TestDeleteMessageResponseError(t *testing.T) {
	var resp deleteItemResponse
	if err := parseResponse(deleteItemErrorDoc("ErrorChangeKeyRequiredForWriteOperations"), &resp); err != nil {
		t.Fatalf("разбор ответа DeleteItem: %v", err)
	}
	var ewsErr *ResponseError
	if err := resp.result(); !errors.As(err, &ewsErr) {
		t.Fatalf("ошибка %v (%T), хочу *ResponseError", err, err)
	}
	if hint := ewsErr.UserHint(); !strings.Contains(hint, "обновите список") {
		t.Errorf("подсказка %q без «обновите список»", hint)
	}
}

// TestDeleteMessageCannotDeleteObject: делегат не может удалить письмо из
// чужого ящика (§13) — подсказка про ИТ-отдел, обход MoveItem запрещён.
func TestDeleteMessageCannotDeleteObject(t *testing.T) {
	var resp deleteItemResponse
	if err := parseResponse(deleteItemErrorDoc("ErrorCannotDeleteObject"), &resp); err != nil {
		t.Fatalf("разбор ответа DeleteItem: %v", err)
	}
	var ewsErr *ResponseError
	if err := resp.result(); !errors.As(err, &ewsErr) {
		t.Fatalf("ошибка %v (%T), хочу *ResponseError", err, err)
	}
	if hint := ewsErr.UserHint(); !strings.Contains(hint, "ИТ-отдел") {
		t.Errorf("подсказка %q без «ИТ-отдел»", hint)
	}
}

func deleteItemErrorDoc(code string) []byte {
	return []byte(`<?xml version="1.0" encoding="utf-8"?>
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"
               xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"
               xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages">
  <soap:Body>
    <m:DeleteItemResponse>
      <m:ResponseMessages>
        <m:DeleteItemResponseMessage ResponseClass="Error">
          <m:MessageText>error</m:MessageText>
          <m:ResponseCode>` + code + `</m:ResponseCode>
        </m:DeleteItemResponseMessage>
      </m:ResponseMessages>
    </m:DeleteItemResponse>
  </soap:Body>
</soap:Envelope>`)
}
