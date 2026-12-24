# dpay Go SDK

Oficjalna biblioteka Go do integracji z API płatności [dpay.pl](https://dpay.pl).

## Wymagania

- Go 1.22 lub nowszy
- Zero zależności runtime - wyłącznie biblioteka standardowa

## Instalacja

```bash
go get github.com/dpayglobal/dpay-go-sdk
```

## Szybki start

```go
import dpay "github.com/dpayglobal/dpay-go-sdk"

client, err := dpay.New("nazwa_serwisu", "twoj_secret_hash")
if err != nil {
    return err
}

payment, err := client.Payments.Register(ctx, &dpay.RegisterPaymentRequest{
    Amount:          dpay.PLN(1050),
    TransactionType: dpay.TransactionTypeTransfers,
    URLs: dpay.ReturnURLs{
        Success: "https://twojsklep.pl/sukces",
        Fail:    "https://twojsklep.pl/blad",
        IPN:     "https://twojsklep.pl/ipn",
    },
    Description: dpay.String("Zamówienie #1234"),
    Custom:      dpay.String("order-1234"),
})
if err != nil {
    return err
}

if url := payment.RedirectURL(); url != "" {
    http.Redirect(w, r, url, http.StatusSeeOther)
}
```

Pola opcjonalne są wskaźnikami. `nil` pomija pole, a `dpay.Bool(false)` wysyła
`false` - to rozróżnienie ma znaczenie dla API. Do budowania wskaźników służą
`dpay.String`, `dpay.Bool`, `dpay.Int` i `dpay.Int64`, a dla innych typów `dpay.Ptr`.

## Waluta

Waluta płatności to waluta kwoty `Money`. Kwota w innej walucie niż PLN wysyła `currency_code` sama
(od 0.3.0), np. CZK dla banków czeskich, EUR dla MB WAY, Multibanco i banków słowackich. Serwis musi mieć
tę walutę włączoną (`CurrencyPLN`, `CurrencyEUR`, `CurrencyCZK`, `CurrencyUSD`, `CurrencyRON`).

```go
amount, err := dpay.NewMoney(49900, dpay.CurrencyCZK)

payment, err := client.Payments.Register(ctx, &dpay.RegisterPaymentRequest{
    Amount:          amount,
    TransactionType: dpay.TransactionTypeTransfers,
    URLs:            urls,
})
```

`CurrencyCode` (także razem z `PhoneNumber`) przyjmuje tylko walutę kwoty - `dpay.PLN(...)` z kodem `EUR`
kończy się błędem `ErrInvalidArgument`.

## MB WAY i kanały bezpośrednie

Kanał bezpośredni (`Channel`) wymaga emaila, imienia i nazwiska płatnika (`Payer`) oraz `AcceptTos`.
MB WAY wymaga dodatkowo kanału `373` i pełnego `DeviceInfo` z `BrowserJavaEnabled` - SDK sprawdza to
przed wysłaniem (API odpowiedziałoby 422). Kanały `tester`, `paypal`, `installment` i `paysafecard` nie są
kanałami bezpośrednimi, a pusty kanał (`dpay.String("")`) oznacza brak kanału, jak przed 0.3.0.

```go
amount, _ := dpay.NewMoney(1250, dpay.CurrencyEUR)

payment, err := client.Payments.Register(ctx, &dpay.RegisterPaymentRequest{
    Amount:          amount,
    TransactionType: dpay.TransactionTypeMBWayDirect,
    URLs:            urls,
    PhoneNumber:     dpay.String("+351912345678"),
    Channel:         dpay.String("373"),
    Payer: &dpay.Payer{
        Email:     dpay.String("cliente@example.pt"),
        FirstName: dpay.String("Joao"),
        LastName:  dpay.String("Silva"),
    },
    AcceptTos: dpay.Bool(true),
    DeviceInfo: &dpay.DeviceInfo{
        BrowserAcceptHeader: accept, BrowserLanguage: "pt-PT", BrowserColorDepth: 24,
        BrowserScreenHeight: 1080, BrowserScreenWidth: 1920, BrowserTZ: 0, BrowserUserAgent: userAgent,
        SystemFamily: "Win32", GeoLocalization: "38.72,-9.14", DeviceID: deviceID, ApplicationName: "Netscape",
        BrowserJavaEnabled: dpay.Bool(false),
    },
})
```

Multibanco (kanał `390`, EUR) zwraca referencję do pokazania płatnikowi:

```go
if reference := payment.Multibanco(); reference != nil {
    reference.Entity()    // encja, 5 cyfr
    reference.Reference() // referencja, 9 cyfr; Amount(), ExpiresAt()
}
```

Odpowiedź "Transaction paid" (płatność już opłacona) niesie transakcję w `payment.PaidTransaction()`.

## Płatności cykliczne

Rejestracja idzie razem z płatnością kodem BLIK klienta (kwota `0` - sama zgoda, więcej - opłata inicjalna).
Kolejne obciążenia wysyła Twój serwer, bez kodu.

```go
urls := dpay.ReturnURLs{Success: "https://twojsklep.pl/sukces", Fail: "https://twojsklep.pl/blad"}

registration, err := client.Payments.Register(ctx, &dpay.RegisterPaymentRequest{
    Amount:          dpay.PLN(0),
    TransactionType: dpay.TransactionTypeTransfers,
    URLs:            urls,
    BlikCode:        dpay.String(kodBlik),
    UserAgent:       dpay.String(r.UserAgent()),
    UserIP:          dpay.String(clientIP),
    RecurringRegistration: &dpay.RecurringRegistration{
        Label:    "Abonament Premium",
        Model:    dpay.RecurringModelOnDemand,
        TermsURL: "https://twojsklep.pl/regulamin",
        Alias:    dpay.String("SUB-1234"),
    },
})

charge, err := client.Payments.Register(ctx, &dpay.RegisterPaymentRequest{
    Amount:          dpay.PLN(4999),
    TransactionType: dpay.TransactionTypeTransfers,
    URLs:            urls,
    RecurringAlias:  dpay.String("SUB-1234"),
    Description:     dpay.String("Abonament Premium 10/2026"),
})

status, err := client.Recurring.Status(ctx, "SUB-1234")   // ACTIVE, INACTIVE, UNREGISTERED, EXPIRED, DECLINED
retry, err := client.Recurring.Retry(ctx, charge.TransactionID()) // po odmowie, np. INSUFFICIENT_FUNDS
state, err := client.Recurring.Cancel(ctx, "SUB-1234", dpay.WithCancelReason("Rezygnacja klienta"))
```

Model A (`RecurringModelAutomatic`) wymaga `Frequency`, `LimitAmt`, `TotLimitAmt`, `ExpirationDate`
i `InitDate`, model O (`RecurringModelOnDemand`) ich zabrania, w modelu M (`RecurringModelManual`)
są opcjonalne - SDK sprawdza to przed wysłaniem. Kwoty limitów podajesz w groszach.

Obciążenie wiąże alias z sumą kontrolną, a anulowanie ma własną sumę - SDK liczy obie.
Ponowienie, którego API nie dopuszcza, kończy się błędem `ErrInvalidRequest` z powodem w
`apiErr.FieldErrors["retry"]` (np. `DECLINE_NOT_RETRYABLE`). Limity API: `Status` do 60,
`Retry` i `Cancel` do 30 zapytań na minutę (licznik wspólny z resztą API płatności z tego
adresu IP) - nie odpytuj statusu w pętli, wynik przychodzi webhookiem.
Powód odmowy ponowienia to jedna ze stałych `RetryRefusal` (`RetryRefusalDeclineNotRetryable` i inne).
Zmiany statusu płatności cyklicznej przychodzą też jako IPN `alias_update` (patrz Obsługa IPN).

## Webhooki

Zdarzenia (`payment.succeeded`, `refund.failed`, `recurring_payment.canceled` i inne) są podpisane.
Weryfikuj je na surowym body, przed parsowaniem JSON:

```go
func webhookHandler(w http.ResponseWriter, r *http.Request) {
    body, err := io.ReadAll(r.Body)
    if err != nil {
        http.Error(w, "cannot read body", http.StatusBadRequest)
        return
    }

    // sekret endpointu z panelu; w czasie rotacji podaj oba sekrety
    event, err := dpay.VerifyWebhook(body, r.Header, "whsec_...")
    if err != nil {
        http.Error(w, "invalid signature", http.StatusBadRequest)
        return
    }

    // PaymentObject, nil dla innych obiektów
    if payment := event.Payment(); payment != nil {
        if payment.Status() == dpay.PaymentObjectStatusSucceeded {
            markOrderAsPaid(payment.MerchantReference(), payment.Amount()) // Money: grosze i waluta
        }
        if failure := payment.Failure(); failure != nil && failure.IsRetryable() {
            // np. dpay.DeclineCodeInsufficientFunds - klient może zapłacić ponownie
        }
    }
    w.WriteHeader(http.StatusOK)
}
```

Obiekty: `event.Payment()`, `event.Refund()`, `event.RecurringPayment()`, `event.Payout()`; surowa mapa -
`event.Object()`. Kody odmów to stałe `DeclineCode` (lista: `dpay.DeclineCodes()`), kategorie - `FailureCategory`.

`VerifyWebhook` sprawdza podpis `v1` i znacznik czasu (tolerancja 5 minut). Inną tolerancję
albo własny zegar ustawisz w `dpay.WebhookVerifier{Secrets: ..., Tolerance: ..., Now: ...}`.
Niepoprawny podpis to `ErrSignature`, a sekret, który nie jest base64, to `ErrInvalidArgument`.

Deduplikuj zdarzenia po `event.ID()`. Historię zdarzeń (np. po awarii endpointu) pobierzesz przez
`client.Events.Iterate`:

```go
events := client.Events.Iterate(ctx, &dpay.EventListParams{
    Types: []dpay.WebhookEventType{dpay.WebhookEventTypePaymentSucceeded},
})
for events.Next() {
    handle(events.Event())
}
if err := events.Err(); err != nil {
    // ...
}
```

Własny adres zdarzeń jednej płatności (podpisywany sekretem webhooków serwisu):
`RegisterPaymentRequest.Webhook = &dpay.WebhookTarget{URL: "https://twojsklep.pl/webhooks"}`.
Pole `Reference` (do 64 znaków) wraca w zdarzeniach jako `references.merchant`.

## Obsługa IPN

IPN przychodzi tylko wtedy, gdy podasz adres IPN w `ReturnURLs.IPN` (IPN `alias_update` także na `AliasIPNURL`).

dpay.pl uznaje IPN za dostarczony wyłącznie, gdy body odpowiedzi to dokładnie `OK`.
Kod HTTP nie jest sprawdzany. Zawsze weryfikuj kwotę z własnym zamówieniem.

```go
func ipnHandler(w http.ResponseWriter, r *http.Request) {
    body, err := io.ReadAll(r.Body)
    if err != nil {
        http.Error(w, "cannot read body", http.StatusBadRequest)
        return
    }

    event, err := dpay.VerifyIPN(body, "twoj_secret_hash")
    if err != nil {
        http.Error(w, "invalid signature", http.StatusBadRequest)
        return
    }

    switch {
    case event.IsTransfer():
        markOrderAsPaid(event.ID(), event.Amount())
    case event.IsAliasUpdate():
        alias := event.AliasUpdate() // ChangeType(), AliasType(), AliasStatus(), ...
        _ = alias
    }

    fmt.Fprint(w, dpay.IPNAck)
}
```

IPN `alias_update` (zmiana aliasu BLIK OneClick lub płatności cyklicznej) przychodzi na `AliasIPNURL`,
a bez niego na adres IPN. Ma inny podpis (`sha256(id . hash . type . version)`) - `VerifyIPN` rozpoznaje go
po `type`, więc zawsze sprawdzaj typ (`IsTransfer()`) przed oznaczeniem zamówienia jako opłaconego: `ID()`
to wtedy płatność, która zarejestrowała alias, a `Amount()` jest puste. Podpis nie obejmuje pól aliasu
(`AliasUpdate()`) - przed reakcją na zmianę potwierdź stan przez `client.Recurring.Status()`
lub `client.Blik.Alias()`.

`event.Amount()` to surowy string dziesiętny - payload IPN nie niesie waluty,
więc porównaj go z kwotą własnego zamówienia.

## Zwroty

```go
client.Refunds.Create(ctx, "identyfikator-transakcji")
client.Refunds.Create(ctx, "identyfikator-transakcji",
    dpay.WithRefundAmount(dpay.PLN(500)),
    dpay.WithRefundReason("reklamacja"))

// Odpowiedź oznacza przyjęcie zwrotu - wynik przychodzi zdarzeniem refund.succeeded / refund.failed
client.Refunds.Create(ctx, "identyfikator-transakcji",
    dpay.WithRefundAmount(dpay.PLN(500)),
    dpay.WithRefundWebhook(dpay.WebhookTarget{
        URL: "https://twojsklep.pl/webhooks/zwroty",
        Events: []dpay.WebhookEventType{
            dpay.WebhookEventTypeRefundSucceeded,
            dpay.WebhookEventTypeRefundFailed,
        },
    }))

// Własny identyfikator zwrotu (nagłówek DigitalPayments-PSP-Message-ID) - tytuł przelewu "dpay.pl zwrot RET-1234"
client.Refunds.Create(ctx, "identyfikator-transakcji",
    dpay.WithRefundAmount(dpay.PLN(500)),
    dpay.WithRefundMessageID("RET-1234"))

availability, err := client.Refunds.CheckAvailability(ctx, "identyfikator-transakcji")
if err == nil && availability.IsAvailable() {
    // ...
}
```

`CheckAvailability` rozstrzyga po treści odpowiedzi, nie po liście kodów: HTTP 200 i każda odpowiedź 4xx
z kluczem `refund` to wynik (nie błąd) - dziś odmowy biznesowe 400, 402, 404 (transakcja nie istnieje), 406,
409, 410, 411, 423 i biznesowe 401; przyczynę rozróżnia `HTTPStatus()`. Błędem są: błędna suma kontrolna
(401 "Unauthorized request"), każda odpowiedź bez klucza `refund` - tak API odpowiada na błędy walidacji (422)
i limit zapytań (429) - oraz każde 5xx, także z kluczem `refund`.

Identyfikator transakcji, powód i adres webhooka są wysyłane i podpisywane bez białych i niewidocznych znaków
na brzegach - API panelu przycina je przed sprawdzeniem sumy kontrolnej (patrz [Białe znaki](#białe-znaki-w-api-panelu)).

## Szczegóły transakcji i banki

```go
transaction, err := client.Payments.Details(ctx, "identyfikator-transakcji")
transaction.IsPaid()
transaction.AvailableRefundAmount().String()
transaction.Refunds()

transaction.Rate()  // prowizja, np. "1.49"
transaction.URLs()  // TransactionURLs: Success(), Fail(), IPN()

banks, err := client.Banks.ForService(ctx)
```

## Wypłaty

```go
processed := dpay.PayoutStateProcessed
payouts := client.Payouts.Iterate(ctx, &dpay.PayoutListParams{
    DateFrom: dpay.String("2026-08-01"),
    State:    &processed,
})
for payouts.Next() {
    settlement, err := client.Payouts.DetailsFull(ctx, payouts.Payout().ID(), nil)
    if err != nil {
        return err
    }
    for _, position := range settlement.Positions() {
        position.PaymentID() // transakcja z IPN; Custom(), Net(), Fee(), Gross()
    }
}
if err := payouts.Err(); err != nil {
    return err
}
```

`Payouts.List` zwraca jedną stronę (`PerPage` do 200), `Payouts.DetailsFull` - sumy całego rozliczenia
(`SummaryNet()`, `SummaryCount()`) i stronę pozycji (`PerPage` do 500). Kwoty są w walucie wypłaty
(`Currency()`, PLN gdy API jej nie podaje). Nieznany stan (`State`) lub typ (`Type`) wypłaty i pusta data
kończą się błędem `ErrInvalidArgument`.

### Białe znaki w API panelu

API panelu (`Refunds`, `Payments.Details()`, `Banks.ForService()`, `Payouts`) przycina każdy łańcuch żądania
przed sprawdzeniem sumy kontrolnej - spacje, tabulatory i znaki nowej linii, ale też spacje Unicode (np. U+00A0,
U+3000) i znaki niewidoczne (np. U+200B, U+FEFF); to inny zbiór niż `strings.TrimSpace`. SDK wysyła i podpisuje
te wartości (także nazwę serwisu) już przycięte, więc `" 2026-08-01\n"` trafia do API jako `"2026-08-01"`.
Identyfikator transakcji, nazwa serwisu i daty, z których nic nie zostaje, kończą się błędem `ErrInvalidArgument`
(`transaction_id must not be empty`); powód zwrotu, z którego nic nie zostaje, jest wysyłany jako pusty. Żądania
API płatności nie są przycinane.

## Karty S2S

```go
publicKey, err := client.Cards.PublicKey(ctx)
encrypted, err := dpay.EncryptCard(
    dpay.CardData{PAN: "4111111111111111", CVV: "123", Expiry: "12/28"},
    transactionID,
    publicKey,
)

result, err := client.Cards.PayOTP(ctx, transactionID, &dpay.CardPaymentRequest{
    DeviceInfo:        deviceInfo,
    EncryptedCardData: dpay.String(encrypted),
})

switch {
case result.RequiresThreeDSForm():
    fmt.Fprint(w, result.ThreeDSFormHTML())
case result.RequiresRedirect():
    http.Redirect(w, r, result.RedirectURL(), http.StatusSeeOther)
case result.HasDCCOffer():
    offer := result.DCCOffer()
    _ = offer.DeclarationText()
}
```

Klucz publiczny jest rotowany - pobieraj go przed każdą próbą płatności,
nie buforuj.

Capture wymaga kwoty (częściowe pobrania do wysokości autoryzacji), anulowanie
bez kwoty (`nil`) zwalnia całą niepobraną resztę. SDK dodaje do obu `service`
i sumę kontrolną operacji:

```go
client.Cards.Capture(ctx, transactionID, dpay.PLN(2999))
client.Cards.Capture(ctx, transactionID, dpay.PLN(2999),
    dpay.WithCaptureWebhook(dpay.WebhookTarget{URL: "https://twojsklep.pl/webhooks/capture"}))
client.Cards.Cancel(ctx, transactionID, nil)
```

Wynik capture przychodzi zdarzeniem `payment.captured` - IPN typu `capture` nie jest już wysyłany.

## dpay Connect

`ConnectClient` jest dla platform (partnerów), które zakładają konta sprzedawcom i działają w ich imieniu. Ma własny
klucz API - bez nazwy serwisu, Secret Hash i sum kontrolnych - i nie zmienia nic w `Client`.

```go
connect, err := dpay.NewConnect("dp_test_...")
```

Sprzedawcę wskazuje Twoja referencja (`ref`): litery, cyfry, `.`, `_` i `-`, najwyżej 128 znaków. O trybie (sandbox
czy produkcja) decyduje konto partnera, nie prefiks klucza.

### Onboarding sprzedawcy

```go
consents, err := connect.Consents.List(ctx, "") // pokaż zgody sprzedawcy: Title(), ContentMarkdown()

_, err = connect.Onboarding.Create(ctx, &dpay.OnboardingRequest{
    PartnerExternalRef: "seller-42",
    FirstName:          dpay.String("Jan"),
    LastName:           dpay.String("Przykładowy"),
    Email:              dpay.String("jan@sprzedawca.example"),
    Phone:              dpay.String("500600700"),
    Consents:           []int64{1, 2}, // ID() zaakceptowanych zgód
})
_, err = connect.Onboarding.UpdateCompany(ctx, "seller-42", &dpay.ConnectCompany{
    HasNIP:      dpay.Bool(true),
    NIP:         dpay.String("..."),
    CompanyName: dpay.String("..."),
    // ...
})

finalization, err := connect.Onboarding.Finalize(ctx, "seller-42")
if err != nil {
    return err
}
if next := finalization.NextAction(); next != nil && next.URL() != "" {
    http.Redirect(w, r, next.URL(), http.StatusSeeOther) // dalszy krok na stronie dpay
}
```

Dane segmentów to struktury z polami API; sprawdza je API (`APIError.FieldErrors`), a każda aktualizacja zastępuje
cały segment. `nil` pomija pole, a `dpay.Bool(false)`, `dpay.String("")` i pusta lista są wysyłane. Pole, które ma mieć
wartość `null`, podaj z nazwy w `NullFields`, np. `NullFields: []string{"apartment_number"}`. Pozostałe metody:
`UpdateBankAccount()`, `UpdateIdentity()`, `UpdateRepresentation()`, `UploadDocument()` (`NewConnectDocument`,
`NewRegulatedDocument`), `AddBeneficiary()`, `RemoveBeneficiary()`, a także `connect.Invitations` (zaproszenia
reprezentantów i beneficjentów) i `connect.Activation` (opłata aktywacyjna i sprawdzenie właściciela rachunku).

### Płatność w imieniu sprzedawcy

```go
payment, err := connect.Payments.Register(ctx, "seller-42", &dpay.RegisterPaymentRequest{
    Amount:          dpay.PLN(10000),
    TransactionType: dpay.TransactionTypeTransfers,
    URLs:            urls,
    Description:     dpay.String("Zamówienie #1234"),
    ConnectFee:      &dpay.ConnectFee{Amount: dpay.Ptr(dpay.PLN(500))}, // opcjonalnie: Twoja opłata za tę płatność
}, "order-1234-1")

var rejected *dpay.PaymentRejectedError
if errors.As(err, &rejected) {
    // odmowa jest zapisana pod tym kluczem - kolejna próba potrzebuje nowego, np. "order-1234-2"
    return err
}
if err != nil {
    return err
}
payment.RedirectURL()
payment.IsIdempotentReplay() // true - płatność z wcześniejszego żądania z tym kluczem
```

Connect obsługuje PLN i `TransactionTypeTransfers`. Zlecenie wypłaty, preautoryzację i płatności cykliczne SDK
odrzuca przed wysłaniem.

### Klucze idempotencji

Klucz jest wymagany w `Payments.Register()`, `Refunds.Create()` i `Payouts.Create()`, a SDK nigdy nie tworzy go
sam i nie ponawia żądań (wyłącza też samoczynne powtórzenie przez `net/http` po zerwanym połączeniu). Zapisz go przed
wysłaniem:

- błąd sieci (`ErrTransport`) lub 5xx (`ErrServer`) - powtórz z tym samym kluczem i tymi samymi danymi;
- `PAYMENT_IN_PROGRESS` lub `PAYMENT_PENDING_RECONCILIATION` (`APIError.ErrorCode`, HTTP 409) - wynik nie jest jeszcze
  znany, nie używaj nowego klucza;
- odmowa płatności, nieudany zwrot lub nieudana wypłata - nowa próba potrzebuje nowego klucza.

Wypłata bez obiektu wypłaty w odpowiedzi (`Payout()` zwraca `nil`) nie jest chroniona kluczem: powtórka po
zakończeniu pierwszej zleca kolejną wypłatę dostępnego salda.

### Zwroty, wypłaty i dane sprzedawcy

```go
refundRequest := &dpay.ConnectRefundRequest{
    TransactionID: payment.TransactionID(),
    Amount:        dpay.Ptr(dpay.PLN(2500)), // nil zwraca wszystko, co jeszcze nie zostało zwrócone
    Reason:        dpay.String("Zwrot towaru"),
}
preview, err := connect.Refunds.Preview(ctx, "seller-42", refundRequest)
if err != nil {
    return err
}
if preview.CanRequest() {
    refund, err := connect.Refunds.Create(ctx, "seller-42", refundRequest, "refund-77")
    if err != nil {
        return err
    }
    refund.IsSucceeded() // IsFailed(), IsPending() - wtedy powtórz z tym samym kluczem
}

payout, err := connect.Payouts.Create(ctx, "seller-42", "payout-seller-42-2026-12-01") // całe dostępne saldo
if err != nil {
    return err
}
payout.IsFailed()

seller, err := connect.Merchants.Get(ctx, "seller-42")
if err != nil {
    return err
}
seller.Balance() // nil dla sprzedawcy, który miał już konto dpay - wtedy ConnectBalance()

transactions := connect.Merchants.IterateTransactions(ctx, "seller-42", nil)
for transactions.Next() {
    transactions.Item().Value() // np. "100.00"; RefundedAmountMinor() - grosze
}
if err := transactions.Err(); err != nil {
    return err
}

frame, err := connect.Merchants.AccountFrame(ctx, "seller-42") // EmbedURL() - panel sprzedawcy do osadzenia w iframe
```

Nieudany zwrot i nieudana wypłata to wynik, nie błąd - sprawdź `IsFailed()`. Zwroty płatności produkcyjnych API
odrzuca obecnie kodem `CONNECT_LIVE_REFUND_NOT_READY`.

### Webhooki partnera

`WebhookVerifier` działa tak samo jak dla sprzedawcy. Zdarzenia partnera (`PartnerEventTypes()`) mają obiekty
`Merchant()`, `Reverification()`, `Authorization()`, `ConnectSellerAgreement()`, `Invitation()` i `PartnerPayout()`,
a sprzedawcę wskazuje `MerchantRef()`. Endpoint partnera i adres podany w płatności (`Webhook`) mają różne sekrety
`whsec_...` - weryfikuj każdy adres jego sekretem.

## Obsługa błędów

Rodzaj błędu rozpoznaje się przez `errors.Is`, a szczegóły przez `errors.As`.

```go
payment, err := client.Payments.Register(ctx, request)

switch {
case errors.Is(err, dpay.ErrInvalidRequest):
    var apiErr *dpay.APIError
    errors.As(err, &apiErr)
    log.Print(apiErr.FieldErrors, apiErr.ErrorCode, apiErr.Reason) // np. WEBHOOK_URL_INVALID, https_required
    log.Print(apiErr.TransactionID) // transakcja utworzona przed błędem, np. odrzucone pobranie z karty
    if apiErr.CardError != nil {
        log.Print(apiErr.CardError.Code, apiErr.CardError.DeclineCode) // np. payment_declined, 51 (ISO 8583)
    }

case errors.Is(err, dpay.ErrRateLimit):
    var rateLimit *dpay.RateLimitError
    errors.As(err, &rateLimit)
    log.Print(rateLimit.RetryAfter, rateLimit.Reset) // sekundy; czas Unix odnowienia limitu

case errors.Is(err, dpay.ErrPaymentRejected):
    var rejected *dpay.PaymentRejectedError
    errors.As(err, &rejected)
    log.Print(rejected.TransactionID, rejected.ErrorCode)

case errors.Is(err, dpay.ErrTransport):
    // błąd sieci - status płatności nieznany, użyj Payments.Details
}
```

Odmowa karty z HTTP 200 (`success: false`) to `*CardPaymentError`: `ErrorCode` to komunikat API
(np. `DCC_OFFER_EXPIRED`), a `CardError` - kod odmowy, gdy wystawca go podał.

| Sentinel | Kiedy |
|---|---|
| `ErrAuthentication` | 401 - niepoprawny albo brakujący checksum (`CHECKSUM_REQUIRED`, `INVALID_CHECKSUM`) |
| `ErrInvalidRequest` | 400, 422 |
| `ErrAccessDenied` | 403 |
| `ErrNotFound` | 404 |
| `ErrRateLimit` | 429, `*RateLimitError` niesie `RetryAfter`, `Limit`, `Remaining` i `Reset` |
| `ErrServer` | 5xx |
| `ErrPaymentRejected` | rejestracja odrzucona przy HTTP 200 |
| `ErrCardPayment` | płatność kartą odrzucona przy HTTP 200 |
| `ErrSignature` | niepoprawny podpis IPN albo webhooka |
| `ErrTransport` | awaria sieci |
| `ErrInvalidArgument` | niepoprawny argument lub pole żądania |
| `ErrAPI` | pasuje do każdego błędu zwróconego przez API |

## Konfiguracja

| Opcja | Typ | Opis |
|---|---|---|
| `dpay.New(service, secretHash)` | `string`, `string` | Nazwa Punktu Płatności z panel.dpay.pl i Secret Hash (wymagane) |
| `WithTimeout` | `time.Duration` | Timeout domyślnego klienta HTTP (domyślnie 30 s) |
| `WithHTTPClient` | `HTTPDoer` | Własny transport - proxy, retry, instrumentacja, testy |
| `WithBaseURLs` | `BaseURLs` | Nadpisanie hostów API: `APIPayments` (`api_payments`), `Panel` (`panel`), `Gateway` (`gateway`) |

`dpay.NewConnect(apiKey)` przyjmuje klucz API partnera (`dp_live_...` lub `dp_test_...`) zamiast nazwy serwisu
i Secret Hash; opcje są takie same. Żądania `ConnectClient` mają ten klucz w nagłówku `Authorization` - własny
transport nie powinien go logować.

`HTTPDoer` to jednometodowy interfejs `Do(*http.Request) (*http.Response, error)`,
który `*http.Client` spełnia bez adaptera. Retry i timeouty per żądanie
konfiguruje się własnym `http.Client` lub `RoundTripper`. Anulowanie przez
`context.Context` działa w każdej metodzie.

Domyślny klient **nie podąża za przekierowaniami** - odpowiedź 302 jest
zwracana jako wynik, a nie zamieniana na stronę, pod którą prowadzi. Klient
płatniczy nie powinien ponawiać żądania pod adres wskazany przez odpowiedź,
a dodatkowo tak zachowuje się SDK PHP, więc statusy błędów są w obu takie same.
Jeśli podajesz własny `*http.Client`, ustaw to samo:

```go
client, err := dpay.New("nazwa_serwisu", "twoj_secret_hash",
    dpay.WithHTTPClient(&http.Client{
        Timeout: 30 * time.Second,
        CheckRedirect: func(*http.Request, []*http.Request) error {
            return http.ErrUseLastResponse
        },
    }))
```

## Testowanie integracji

SDK nie dostarcza własnego mocka - wystarczy `httptest` z biblioteki standardowej:

```go
server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    w.Write([]byte(`{"transactionId":"tx-1","msg":"https://secure.dpay.pl/pay/1"}`))
}))
defer server.Close()

client, _ := dpay.New("test", "test", dpay.WithBaseURLs(dpay.BaseURLs{
    APIPayments: server.URL,
    Panel:       server.URL,
}))
```

Jeśli wolisz sprawdzać wysłane żądania bez podnoszenia serwera, zaimplementuj
`dpay.HTTPDoer` - to jednometodowy interfejs, który spełnia też `*http.Client`.

## Zgodność z SDK PHP

To SDK jest portem `dpayglobal/dpay-php-sdk` i utrzymuje parytet na poziomie
wire-protocol: te same ścieżki, ta sama kolejność pól w body, te same checksumy
i podpisy IPN. Parytet jest mierzony, nie deklarowany - testy porównują żądania
bajt w bajt z wektorami wygenerowanymi z żywego SDK PHP, a sumy kontrolne
i podpisy webhooków oraz IPN ze wspólnymi wektorami wszystkich SDK dpay
(`testdata/api_vectors.json`). Przypadki dpay Connect są wspólne dla wszystkich SDK
(`testdata/connect_vectors.json`).

## Licencja

Apache-2.0
