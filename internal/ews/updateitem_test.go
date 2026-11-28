package ews

// Тесты UpdateItem (docs/EWS-REFERENCE.md §12): golden-запрос, разбор
// ответа, ошибка устаревшего ChangeKey с подсказкой.

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

// TestUpdateItemRequestGolden: запрос структурно совпадает с эталоном
// testdata/updateitem_request.xml.golden (шаблон §12): только message:IsRead.
func TestUpdateItemRequestGolden(t *testing.T) {
	data, err := xml.MarshalIndent(newUpdateItemRequest("AAMkAGI2THVSAAA=", "DwAAAB"), "", "  ")
	if err != nil {
		t.Fatalf("маршалинг запроса UpdateItem: %v", err)
	}
	assertXMLLike(t, "запрос UpdateItem", data, fixture(t, "updateitem_request.xml.golden"))
}

// TestMarkRead: разбор ответа — новый ChangeKey из t:ItemId; запрос без
// ChangeKey не уходит.
func TestMarkRead(t *testing.T) {
	mock := newEWSMock(t)
	client := newTestEWSClient(t, mock.Server)
	key, err := client.MarkRead(context.Background(), "AAMkAGI2THVSAAA=", "DwAAAB")
	if err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if key != "CQAAABYAAAAE" {
		t.Fatalf("новый ChangeKey = %q, хочу CQAAABYAAAAE", key)
	}
	if _, err := client.MarkRead(context.Background(), "AAMkAGI2THVSAAA=", ""); err == nil {
		t.Fatal("без ChangeKey запрос не должен уходить")
	}
}

// TestMarkReadResponseError: устаревший ключ → *ResponseError с подсказкой
// «обновите список» (EWS-REFERENCE.md §9).
func TestMarkReadResponseError(t *testing.T) {
	doc := []byte(`<?xml version="1.0" encoding="utf-8"?>
<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"
               xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"
               xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages">
  <soap:Body>
    <m:UpdateItemResponse>
      <m:ResponseMessages>
        <m:UpdateItemResponseMessage ResponseClass="Error">
          <m:MessageText>The ChangeKey is stale.</m:MessageText>
          <m:ResponseCode>ErrorChangeKeyRequiredForWriteOperations</m:ResponseCode>
        </m:UpdateItemResponseMessage>
      </m:ResponseMessages>
    </m:UpdateItemResponse>
  </soap:Body>
</soap:Envelope>`)
	var resp updateItemResponse
	if err := parseResponse(doc, &resp); err != nil {
		t.Fatalf("разбор ответа UpdateItem: %v", err)
	}
	_, err := resp.result()
	var ewsErr *ResponseError
	if !errors.As(err, &ewsErr) {
		t.Fatalf("ошибка %v (%T), хочу *ResponseError", err, err)
	}
	if hint := ewsErr.UserHint(); !strings.Contains(hint, "обновите список") {
		t.Errorf("подсказка %q без «обновите список»", hint)
	}
}
