# gowright — Полная инструкция с примерами

> Минималистичный фреймворк для браузерного тестирования на Go, вдохновлённый Playwright.

---

## Содержание

1. [Установка и требования](#1-установка-и-требования)
2. [Быстрый старт](#2-быстрый-старт)
3. [Конфигурация (YAML)](#3-конфигурация-yaml)
4. [Browser — запуск браузера](#4-browser--запуск-браузера)
5. [Page — работа со страницей](#5-page--работа-со-страницей)
6. [Locator — работа с элементами](#6-locator--работа-с-элементами)
7. [Expect — утверждения](#7-expect--утверждения)
8. [Suite — общий браузер для всех тестов](#8-suite--общий-браузер-для-всех-тестов)
9. [Hooks — BeforeEach / AfterEach](#9-hooks--beforeeach--aftereach)
10. [Network — сеть и HAR-логи](#10-network--сеть-и-har-логи)
11. [Ожидания — Wait*](#11-ожидания--wait)
12. [Аутентификация](#12-аутентификация)
13. [Media — видео, скриншоты, визуальные диффы](#13-media--видео-скриншоты-визуальные-диффы)
14. [Retry — нестабильные тесты](#14-retry--нестабильные-тесты)
15. [BrowserPool — параллельный запуск](#15-browserpool--параллельный-запуск)
16. [Page Object Model](#16-page-object-model)
17. [Reporters — HTML и Allure](#17-reporters--html-и-allure)
18. [Driver — мультибраузерность](#18-driver--мультибраузерность)
19. [Переменные окружения](#19-переменные-окружения)
20. [CI/CD — GitHub Actions](#20-cicd--github-actions)
21. [Полный пример проекта](#21-полный-пример-проекта)

---

## 1. Установка и требования

### Зависимости

| Требование | Версия |
|---|---|
| Go | 1.21+ |
| Chrome / Chromium | любая актуальная |

Chrome должен быть доступен через системный `PATH`. На CI используйте `google-chrome-stable`.

### Установка модуля

```bash
go get github.com/gowright/gowright
```

### Структура тестового проекта

```
myapp/
├── go.mod
├── go.sum
├── gowright.config.yaml       ← конфиг фреймворка
└── e2e/
    ├── suite_test.go          ← TestMain, Suite, репортеры
    ├── home_test.go
    ├── login_test.go
    ├── pages/                 ← Page Object Model
    │   ├── login_page.go
    │   └── dashboard_page.go
    └── testdata/
        ├── screenshots/       ← авто-скриншоты при провале
        ├── snapshots/         ← baseline для визуальных диффов
        ├── recordings/        ← кадры видеозаписи
        └── report.html        ← HTML-отчёт
```

---

## 2. Быстрый старт

Минимальный тест без какой-либо настройки:

```go
package e2e_test

import (
    "testing"
    "github.com/gowright/gowright"
)

func TestHomePage(t *testing.T) {
    // Запустить браузер, открыть страницу, закрыть при завершении теста.
    page := gowright.NewPage(t)

    if err := page.Goto("https://example.com"); err != nil {
        t.Fatal(err)
    }

    // Проверить заголовок страницы.
    gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")

    // Проверить текст элемента.
    gowright.ExpectLocator(t, page.Locator("h1")).ToHaveText("Example Domain")
}
```

```bash
# Запустить все e2e-тесты
go test ./e2e/... -v

# Запустить конкретный тест
go test ./e2e/... -run TestHomePage -v

# Смотреть браузер во время теста
GOWRIGHT_HEADLESS=false go test ./e2e/... -v
```

---

## 3. Конфигурация (YAML)

Создайте `gowright.config.yaml` в корне проекта. Все поля необязательны — используются разумные значения по умолчанию.

```yaml
# gowright.config.yaml

browser:
  headless: true          # false — браузер видим во время теста
  slow_mo_ms: 0           # задержка между действиями в мс (для отладки: 100–500)
  timeout_s: 30           # таймаут каждого действия/навигации в секундах
  args:
    - "--window-size=1440,900"
    - "--disable-dev-shm-usage"    # обязательно для Docker и CI
    - "--no-sandbox"               # для запуска от root в контейнере

# Базовый URL — подставляется перед page.Goto("/path")
base_url: "https://staging.myapp.com"

# Количество повторных попыток для нестабильных тестов
retries: 2

screenshots:
  on_failure: true
  dir: "e2e/testdata/screenshots"

snapshots:
  dir:       "e2e/testdata/snapshots"
  threshold: 0.1        # максимально допустимый % отличающихся пикселей

reporters:
  html:
    enabled: true
    output:  "e2e/testdata/report.html"
    title:   "MyApp E2E Tests"
  allure:
    enabled:    false
    output_dir: "allure-results"
```

### Загрузка конфига в тестах

```go
// Загрузить gowright.config.yaml из текущей директории.
cfg, err := gowright.LoadConfig("")
if err != nil {
    panic(err)
}

// Указать произвольный путь.
cfg, err = gowright.LoadConfig("ci/gowright.staging.yaml")

// Создать Suite из конфига (самый удобный способ).
suite := gowright.NewSuiteFromConfig(cfg)

// Получить LaunchOptions из конфига.
launchOpts := cfg.ToLaunchOptions()

// Получить TestOptions из конфига.
testOpts := cfg.ToTestOptions()
```

---

## 4. Browser — запуск браузера

`Browser` — это один запущенный браузерный процесс. Из него создаются вкладки (`Page`).

### Запуск с настройками по умолчанию

```go
// Headless=true, Timeout=30s
browser, err := gowright.Launch()
if err != nil {
    log.Fatal(err)
}
defer browser.Close()
```

### Запуск с кастомными опциями

```go
browser, err := gowright.Launch(gowright.LaunchOptions{
    Headless: false,                    // видимый браузер
    SlowMo:   150 * time.Millisecond,  // задержка 150мс между каждым действием
    Timeout:  60 * time.Second,        // таймаут по умолчанию
    Args: []string{
        "--window-size=1920,1080",
        "--disable-dev-shm-usage",
        "--no-sandbox",
    },
})
```

### Открытие страницы

```go
page, err := browser.NewPage()
if err != nil {
    log.Fatal(err)
}
defer page.Close()

page.Goto("https://example.com")
```

### Жизненный цикл в TestMain

```go
var browser *gowright.Browser

func TestMain(m *testing.M) {
    var err error
    browser, err = gowright.Launch(gowright.LaunchOptions{Headless: true})
    if err != nil {
        log.Fatal(err)
    }

    code := m.Run()

    browser.Close()
    os.Exit(code)
}
```

---

## 5. Page — работа со страницей

### Навигация

```go
// Перейти по URL (ждёт загрузки body)
err := page.Goto("https://example.com")

// Перейти и дождаться тишины в сети
err = page.Goto("https://example.com", gowright.GotoOptions{
    WaitUntil: "networkidle",
})

// Обновить страницу
err = page.Reload()

// Назад / вперёд
err = page.GoBack()
err = page.GoForward()

// Получить текущий URL и заголовок
url, err := page.URL()
title, err := page.Title()
```

### Ожидания

```go
// Ждать появления элемента в DOM
err := page.WaitForSelector(".loaded")
err = page.WaitForSelector("#results-table")

// Ждать фиксированное время (не рекомендуется в продакшн-тестах)
err = page.WaitForTimeout(500 * time.Millisecond)
```

### Выполнение JavaScript

```go
// Получить количество элементов
var count int
err := page.Evaluate(`document.querySelectorAll("li").length`, &count)
fmt.Println(count) // 5

// Получить строку
var text string
err = page.Evaluate(`document.querySelector("h1").textContent`, &text)

// Получить bool
var isReady bool
err = page.Evaluate(`window.appReady === true`, &isReady)

// Выполнить действие без возвращаемого значения
err = page.Evaluate(`window.scrollTo(0, document.body.scrollHeight)`, nil)

// Сложный JS с объектом
var result map[string]interface{}
err = page.Evaluate(`({
    title: document.title,
    url: window.location.href,
    links: document.links.length
})`, &result)
```

### Скриншоты

```go
// Скриншот видимой области
err := page.Screenshot("testdata/viewport.png")

// Скриншот всей страницы (включая прокрутку)
err = page.Screenshot("testdata/full.png", gowright.ScreenshotOptions{
    FullPage: true,
})
```

### LocalStorage и Cookies

```go
// Запись и чтение localStorage
err := page.LocalStorageSet("auth_token", "Bearer eyJhbGci...")
token, err := page.LocalStorageGet("auth_token")

// Добавить cookie вручную
err = page.AddCookie("session_id", "abc123", "example.com")

// Очистить все cookies
err = page.ClearCookies()
```

---

## 6. Locator — работа с элементами

`Locator` — ленивый запрос к элементу. Реальный поиск в DOM происходит только при вызове действия.

### Получение локатора

```go
// По CSS-селектору
loc := page.Locator("button.submit")
loc  = page.Locator("#email")
loc  = page.Locator(`input[name="username"]`)
loc  = page.Locator(".product-card")

// Из множества — первый / последний / по индексу
first := page.Locator("li").First()   // первый <li>
last  := page.Locator("li").Last()    // последний <li>
third := page.Locator("li").Nth(2)    // третий (индекс с 0)
```

### Клики

```go
// Одиночный клик
err := page.Locator("button[type=submit]").Click()

// Двойной клик
err = page.Locator(".editable-cell").DblClick()

// Тач-событие (мобильное тестирование)
err = page.Locator(".mobile-menu").Tap()
```

### Ввод текста

```go
// Очистить поле и ввести текст (самый быстрый способ)
err := page.Locator("#email").Fill("user@example.com")

// Посимвольный ввод с задержкой (для автокомплита)
err = page.Locator("#search").Type("golang test", 80*time.Millisecond)

// Только очистить поле
err = page.Locator("#comment").Clear()

// Нажать именованную клавишу
err = page.Locator("#search").PressKey("Enter")
err = page.Locator("#email").PressKey("Tab")
err = page.Locator("body").PressKey("Escape")
err = page.Locator("#list").PressKey("ArrowDown")
```

### Выпадающие списки и чекбоксы

```go
// Выбрать значение в <select>
err := page.Locator("select#country").SelectOption("RU")
err  = page.Locator("select#language").SelectOption("en")

// Чекбокс / радио
err = page.Locator("#agree").Check()    // отметить
err = page.Locator("#agree").Uncheck()  // снять отметку

// Проверить состояние
checked, err := page.Locator("#agree").IsChecked()
```

### Фокус, наведение, прокрутка

```go
// Переместить фокус
err := page.Locator("#name").Focus()

// Убрать фокус
err = page.Locator("#name").Blur()

// Навести мышь (для ховер-меню)
err = page.Locator(".dropdown-trigger").Hover()

// Прокрутить элемент в видимую область
err = page.Locator(".footer-link").ScrollIntoView()
```

### Чтение состояния элемента

```go
// Текстовое содержимое
text, err := page.Locator("h1").InnerText()
// "Welcome, Alex!"

// HTML-содержимое
html, err := page.Locator(".card").InnerHTML()
// "<strong>Title</strong><p>Body</p>"

// Значение поля формы
value, err := page.Locator("#email").InputValue()
// "user@example.com"

// Атрибут элемента
href, ok, err := page.Locator("a.home").GetAttribute("href")
// href="/", ok=true

class, ok, err := page.Locator("button").GetAttribute("disabled")
// ok=false если атрибута нет

// Видимость / доступность / отмеченность
visible, err := page.Locator(".modal").IsVisible()
enabled, err := page.Locator("button#pay").IsEnabled()
checked, err := page.Locator("#subscribe").IsChecked()

// Количество совпадающих элементов
count, err := page.Locator(".product-card").Count()
// 12
```

### Ожидания на уровне элемента

```go
// Ждать появления элемента
err := page.Locator(".modal").WaitFor()

// Ждать исчезновения элемента
err = page.Locator(".loading-spinner").WaitToBeHidden()
```

### Скриншот отдельного элемента

```go
// Вырезать только кнопку из страницы
err := page.Locator(".hero-banner").Screenshot("testdata/hero.png")
err  = page.Locator("nav").Screenshot("testdata/navigation.png")
err  = page.Locator("#chart-container").Screenshot("testdata/chart.png")
```

---

## 7. Expect — утверждения

Fluent API для проверок. Все методы принимают `testing.TB` и завершают тест при несоответствии.

### Утверждения для страницы

```go
// Точное совпадение заголовка
gowright.ExpectPage(t, page).ToHaveTitle("Главная — MyApp")

// Заголовок содержит строку
gowright.ExpectPage(t, page).ToHaveTitleContaining("MyApp")

// Точное совпадение URL
gowright.ExpectPage(t, page).ToHaveURL("https://example.com/dashboard")

// URL содержит строку
gowright.ExpectPage(t, page).ToHaveURLContaining("/dashboard")

// Цепочка утверждений
gowright.ExpectPage(t, page).
    ToHaveTitle("Корзина — MyApp").
    ToHaveURLContaining("/cart")
```

### Утверждения для элементов

```go
loc := page.Locator("h1")

// Точный текст (пробелы обрезаются)
gowright.ExpectLocator(t, loc).ToHaveText("Добро пожаловать")

// Текст содержит подстроку
gowright.ExpectLocator(t, loc).ToContainText("пожаловать")

// Значение поля формы
gowright.ExpectLocator(t, page.Locator("#email")).ToHaveValue("user@example.com")

// Атрибут
gowright.ExpectLocator(t, page.Locator("a.logo")).ToHaveAttribute("href", "/")

// Видимость
gowright.ExpectLocator(t, page.Locator(".alert")).ToBeVisible()
gowright.ExpectLocator(t, page.Locator(".modal")).ToBeHidden()

// Доступность формы
gowright.ExpectLocator(t, page.Locator("#submit")).ToBeEnabled()
gowright.ExpectLocator(t, page.Locator("#submit")).ToBeDisabled()

// Чекбокс
gowright.ExpectLocator(t, page.Locator("#agree")).ToBeChecked()
gowright.ExpectLocator(t, page.Locator("#newsletter")).ToBeUnchecked()

// Количество элементов
gowright.ExpectLocator(t, page.Locator(".item")).ToHaveCount(5)
gowright.ExpectLocator(t, page.Locator(".item")).ToHaveCountGreaterThan(0)

// Цепочка
gowright.ExpectLocator(t, page.Locator("button#pay")).
    ToBeVisible().
    ToBeEnabled().
    ToContainText("Оплатить")
```

### Типизированные хелперы

```go
// Вместо интерфейсного Expect() можно использовать явные функции:
pa := gowright.ExpectPage(t, page)       // *PageAssertion
la := gowright.ExpectLocator(t, loc)     // *LocatorAssertion
```

---

## 8. Suite — общий браузер для всех тестов

`Suite` держит один браузерный процесс для всех тестов — это быстрее, чем запускать браузер на каждый тест.

### Настройка в TestMain

```go
// e2e/suite_test.go
package e2e_test

import (
    "os"
    "testing"
    "github.com/gowright/gowright"
)

var suite *gowright.Suite

func TestMain(m *testing.M) {
    // Вариант 1: загрузить из gowright.config.yaml
    cfg, err := gowright.LoadConfig("")
    if err != nil {
        panic(err)
    }
    suite = gowright.NewSuiteFromConfig(cfg)

    // Вариант 2: настроить программно
    suite = gowright.NewSuite(gowright.TestOptions{
        Headless:            true,
        Timeout:             30 * time.Second,
        SlowMo:              0,
        ScreenshotOnFailure: true,
        ScreenshotDir:       "testdata/screenshots",
    })

    code := m.Run()
    suite.TearDown() // закрыть браузер + сгенерировать отчёт
    os.Exit(code)
}
```

### Использование в тестах

```go
// Каждый тест получает свою вкладку; она закрывается автоматически.
func TestProductPage(t *testing.T) {
    page := suite.NewPage(t)

    if err := page.Goto("https://example.com/product/42"); err != nil {
        t.Fatal(err)
    }

    gowright.ExpectPage(t, page).ToHaveTitleContaining("Товар")
    gowright.ExpectLocator(t, page.Locator(".price")).ToBeVisible()
}
```

### Standalone NewPage (без Suite)

Подходит для изолированных тестов, которым не нужен общий браузер:

```go
func TestCheckout(t *testing.T) {
    // Запустить браузер → открыть страницу → закрыть всё в t.Cleanup
    page := gowright.NewPage(t)

    page.Goto("https://example.com/checkout")
    gowright.ExpectPage(t, page).ToHaveURLContaining("/checkout")
}
```

---

## 9. Hooks — BeforeEach / AfterEach

Хуки запускаются вокруг каждой страницы созданной через `suite.NewPage(t)`.

### BeforeEach — подготовка перед тестом

```go
// Установить токен авторизации перед каждым тестом
suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
    token := os.Getenv("TEST_AUTH_TOKEN")
    if err := page.LocalStorageSet("auth_token", token); err != nil {
        t.Logf("warning: could not set auth token: %v", err)
    }
})

// Установить язык через cookie
suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
    page.AddCookie("locale", "ru", "example.com")
})

// Авторизоваться через форму перед каждым тестом
suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
    err := page.FillLoginForm("admin@example.com", "secret", gowright.LoginFormOptions{
        URL:             "https://example.com/login",
        WaitAfterSubmit: ".dashboard-header",
    })
    if err != nil {
        t.Fatalf("BeforeEach: login failed: %v", err)
    }
})
```

### AfterEach — действия после теста

```go
// Залогировать финальный URL
suite.AfterEach(func(t testing.TB, page *gowright.Page) {
    if url, err := page.URL(); err == nil {
        t.Logf("test ended at: %s", url)
    }
})

// Записать JS-ошибки консоли (требует chromedp.ListenTarget)
suite.AfterEach(func(t testing.TB, page *gowright.Page) {
    var errors int
    page.Evaluate(`window.__jsErrors ? window.__jsErrors.length : 0`, &errors)
    if errors > 0 {
        t.Logf("warning: %d JS error(s) on page", errors)
    }
})
```

### Несколько хуков

```go
// Хуки регистрируются в порядке добавления и выполняются в том же порядке.
suite.BeforeEach(setLocale)
suite.BeforeEach(setAuthToken)
suite.BeforeEach(clearCart)
// Порядок: setLocale → setAuthToken → clearCart → [тест]
```

### Очистка хуков

```go
// Убрать все хуки (например, для специального тест-класса)
suite.ClearHooks()
```

---

## 10. Network — сеть и HAR-логи

### Захват всего сетевого трафика

```go
func TestNetworkCapture(t *testing.T) {
    page := suite.NewPage(t)

    // Включить запись ДО навигации
    cap := page.CaptureNetwork()

    page.Goto("https://example.com")

    // Получить все записи
    entries := cap.Entries()
    t.Logf("всего запросов: %d", len(entries))

    // Отфильтровать по URL
    apiCalls := cap.FilterByURL("/api/")
    for _, e := range apiCalls {
        t.Logf("%s %s → %d", e.Request.Method, e.Request.URL, e.Response.Status)
    }

    // Сохранить HAR-файл (открывается в Chrome DevTools → Network → Import)
    if err := cap.SaveHAR("testdata/trace.har"); err != nil {
        t.Fatal(err)
    }
}
```

### Проверка API-запросов

```go
func TestAPIIntegration(t *testing.T) {
    page := suite.NewPage(t)
    cap := page.CaptureNetwork()

    page.Goto("https://example.com/dashboard")
    page.WaitForSelector(".data-loaded")

    // Убедиться, что все API-запросы вернули 2xx
    for _, e := range cap.FilterByURL("/api/") {
        if e.Response.Status < 200 || e.Response.Status >= 300 {
            t.Errorf("API error: %s %s → %d",
                e.Request.Method, e.Request.URL, e.Response.Status)
        }
    }

    // Убедиться, что запрос к analytics был сделан
    analytics := cap.FilterByURL("analytics.example.com")
    if len(analytics) == 0 {
        t.Error("analytics tracking request not found")
    }
}
```

### WaitForNavigation

```go
func TestNavigationAfterClick(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com")

    // ВАЖНО: зарегистрировать слушатель ДО клика
    done := page.WaitForNavigation()

    // Кликнуть по ссылке → начнётся навигация
    page.Locator("a.more-info").Click()

    // Дождаться завершения навигации
    if err := <-done; err != nil {
        t.Fatalf("navigation failed: %v", err)
    }

    gowright.ExpectPage(t, page).ToHaveURLContaining("iana.org")
}
```

### WaitForNetworkIdle

```go
func TestSPALoading(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com/dashboard")

    // Дождаться тишины в сети (нет запросов 500мс подряд)
    if err := page.WaitForNetworkIdle(500 * time.Millisecond); err != nil {
        t.Fatal(err)
    }

    // Теперь данные гарантированно загружены
    gowright.ExpectLocator(t, page.Locator(".data-table")).ToBeVisible()
}
```

### WaitForResponse

```go
func TestSaveButton(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com/edit/42")
    page.Locator("#title").Fill("Новый заголовок")

    // Зарегистрировать ожидание ДО действия
    respCh := page.WaitForResponse("/api/items/42")

    // Кликнуть "Сохранить"
    page.Locator("#save-btn").Click()

    // Получить ответ с таймаутом
    select {
    case entry := <-respCh:
        if entry.Response.Status != 200 {
            t.Fatalf("save failed with status %d", entry.Response.Status)
        }
        t.Logf("saved successfully: %d", entry.Response.Status)
    case <-time.After(10 * time.Second):
        t.Fatal("timeout waiting for save response")
    }
}
```

---

## 11. Ожидания — Wait*

### WaitForFunction

```go
// Дождаться флага готовности приложения
err := page.WaitForFunction(`window.appReady === true`)

// Дождаться появления данных
err = page.WaitForFunction(`document.querySelectorAll(".product").length >= 10`)

// Дождаться скрытия прелоадера
err = page.WaitForFunction(
    `document.querySelector(".preloader").style.display === "none"`,
    gowright.WaitForFunctionOptions{
        Polling: 200 * time.Millisecond, // проверять каждые 200мс
        Timeout: 15 * time.Second,       // максимум 15 секунд
    },
)

// Ждать состояния WebSocket-соединения
err = page.WaitForFunction(`window.wsConnected === true`,
    gowright.WaitForFunctionOptions{Polling: 100 * time.Millisecond})
```

### Poll — кастомный опрос

```go
// Общий Poll: повторять функцию до успеха
err := gowright.Poll(func() (bool, error) {
    resp, err := http.Get("https://myapi/health")
    if err != nil {
        return false, nil // продолжать попытки
    }
    defer resp.Body.Close()
    return resp.StatusCode == 200, nil
}, gowright.PollOptions{
    Interval: 500 * time.Millisecond,
    Timeout:  30 * time.Second,
    Message:  "waiting for API to become healthy",
})

// PollPage: опрос с доступом к странице
err = gowright.PollPage(page, func(p *gowright.Page) (bool, error) {
    // Ждать, пока счётчик товаров не станет > 0
    count, err := p.Locator(".cart-count").InnerText()
    if err != nil {
        return false, nil
    }
    return count != "0", nil
}, gowright.PollOptions{
    Interval: 300 * time.Millisecond,
    Timeout:  10 * time.Second,
    Message:  "waiting for cart to have items",
})

// PollPage: проверять условие в DOM
err = gowright.PollPage(page, func(p *gowright.Page) (bool, error) {
    visible, err := p.Locator(".success-message").IsVisible()
    return visible, err
}, gowright.PollOptions{Timeout: 5 * time.Second})
```

---

## 12. Аутентификация

### HTTP Basic Auth

```go
func TestProtectedPage(t *testing.T) {
    page := gowright.NewPage(t)

    // Настроить Basic Auth ДО навигации
    if err := page.BasicAuth("admin", "secret123"); err != nil {
        t.Fatal(err)
    }

    // Браузер автоматически подставит заголовок Authorization
    if err := page.Goto("https://staging.example.com"); err != nil {
        t.Fatal(err)
    }

    gowright.ExpectPage(t, page).ToHaveTitle("Dashboard")
}
```

### Аутентификация через форму

```go
func TestLoginFlow(t *testing.T) {
    page := suite.NewPage(t)

    err := page.FillLoginForm("user@example.com", "password123", gowright.LoginFormOptions{
        // URL для перехода перед заполнением (если не указан — текущая страница)
        URL: "https://example.com/login",

        // CSS-селекторы (опционально — есть умные значения по умолчанию)
        UsernameSelector: `#email`,
        PasswordSelector: `#password`,
        SubmitSelector:   `button[type="submit"]`,

        // Элемент, появление которого подтверждает успешный вход
        WaitAfterSubmit: ".dashboard-welcome",
    })
    if err != nil {
        t.Fatalf("login failed: %v", err)
    }

    gowright.ExpectPage(t, page).ToHaveURLContaining("/dashboard")
}
```

### Повторное использование сессии через BeforeEach

```go
// Один раз логинимся в BeforeEach, и все тесты стартуют авторизованными
suite.BeforeEach(func(t testing.TB, page *gowright.Page) {
    err := page.FillLoginForm("admin@example.com", os.Getenv("ADMIN_PASS"),
        gowright.LoginFormOptions{
            URL:             "https://example.com/login",
            WaitAfterSubmit: ".nav-user-menu",
        })
    if err != nil {
        t.Fatalf("BeforeEach login: %v", err)
    }
})

func TestAdminPanel(t *testing.T) {
    page := suite.NewPage(t) // уже авторизован через BeforeEach
    page.Goto("https://example.com/admin")
    gowright.ExpectPage(t, page).ToHaveTitleContaining("Admin")
}
```

---

## 13. Media — видео, скриншоты, визуальные диффы

### Видеозапись теста (покадровая)

```go
func TestRegistrationFlow(t *testing.T) {
    page := suite.NewPage(t)

    // Начать запись — кадры сохраняются в указанную папку
    rec, err := page.StartRecording("testdata/recordings/registration")
    if err != nil {
        t.Fatal(err)
    }

    // Пройти весь флоу
    page.Goto("https://example.com/register")
    page.Locator("#name").Fill("Александр")
    page.Locator("#email").Fill("alex@example.com")
    page.Locator("#password").Fill("Secure123!")
    page.Locator(`button[type="submit"]`).Click()
    page.WaitForSelector(".success-message")

    // Остановить запись — получить список файлов кадров
    frames, err := rec.Stop()
    if err != nil {
        t.Fatal(err)
    }
    t.Logf("записано %d кадров в %s", len(frames), "testdata/recordings/registration")

    // Скомпилировать в видео через ffmpeg:
    // ffmpeg -r 10 -i frame_%04d.png -c:v libx264 -pix_fmt yuv420p registration.mp4
}
```

### Количество записанных кадров на лету

```go
rec, _ := page.StartRecording("testdata/recordings/checkout")
page.Goto("https://example.com/checkout")
t.Logf("записано кадров: %d", rec.FrameCount())
frames, _ := rec.Stop()
```

### Визуальный diff двух PNG

```go
func TestVisualDiff(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com")
    page.Screenshot("testdata/current.png", gowright.ScreenshotOptions{FullPage: true})

    // Сравнить с эталоном
    // threshold: 10 — допуск на субпиксельный рендеринг (0 = точное совпадение)
    result, err := gowright.VisualDiff(
        "testdata/baseline.png",
        "testdata/current.png",
        10, // порог разницы на канал (0–255)
    )
    if err != nil {
        t.Fatal(err)
    }

    t.Logf("разница: %.4f%% (%d / %d пикселей)",
        result.DiffPercent, result.DiffPixels, result.TotalPixels)

    if result.DiffPercent > 0.5 {
        // Сохранить изображение с подсвеченными отличиями
        result.SaveDiffImage("testdata/diff.png")
        t.Fatalf("визуальная регрессия: %.4f%%", result.DiffPercent)
    }
}
```

### Snapshot-тестирование

```go
// Автоматическое управление baseline:
// — Первый запуск: baseline не существует → сохраняет скриншот как baseline
// — Последующие запуски: сравнивает с baseline, падает если diff > threshold
// — GOWRIGHT_UPDATE_SNAPSHOTS=true → перезаписывает baseline

func TestHomePageSnapshot(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com")

    // Минимальная запись
    gowright.SnapshotMatch(t, "home-page", page)
}

func TestDashboardSnapshot(t *testing.T) {
    page := suite.NewPage(t)
    page.Goto("https://example.com/dashboard")
    page.WaitForNetworkIdle(500 * time.Millisecond)

    // С кастомными настройками
    gowright.SnapshotMatch(t, "dashboard", page, gowright.SnapshotOptions{
        Threshold:      0.5,  // допустимо 0.5% отличий
        PixelThreshold: 15,   // допуск на антиалиасинг
        Dir:            "testdata/snapshots",
    })
}

// Обновить все baseline:
// GOWRIGHT_UPDATE_SNAPSHOTS=true go test ./e2e/... -v
```

---

## 14. Retry — нестабильные тесты

### Retry — базовый

```go
func TestFlakyAPI(t *testing.T) {
    gowright.Retry(t, func(t testing.TB) {
        page := suite.NewPage(t)

        if err := page.Goto("https://flaky-service.example.com"); err != nil {
            t.Fatalf("navigation failed: %v", err)
        }

        // Если тест падает — будет повторён автоматически
        gowright.ExpectPage(t, page).ToHaveTitle("Dashboard")

    }, gowright.RetryOptions{
        MaxAttempts: 3,
        Delay:       500 * time.Millisecond,
    })
}
```

### RetryWithPage — свежая страница на каждую попытку

```go
// Каждая попытка получает чистую страницу → нет состояния от предыдущей попытки
func TestPaymentFlow(t *testing.T) {
    gowright.RetryWithPage(t, suite, func(t testing.TB, page *gowright.Page) {
        page.Goto("https://example.com/cart")
        page.Locator("#checkout-btn").Click()

        // Ждать страницу оплаты
        if err := page.WaitForSelector(".payment-form"); err != nil {
            t.Fatalf("payment form not found: %v", err)
        }

        page.Locator("#card-number").Fill("4242 4242 4242 4242")
        page.Locator("#expiry").Fill("12/26")
        page.Locator("#cvv").Fill("123")

        done := page.WaitForNavigation()
        page.Locator("#pay-btn").Click()
        if err := <-done; err != nil {
            t.Fatalf("navigation after payment: %v", err)
        }

        gowright.ExpectPage(t, page).ToHaveURLContaining("/success")

    }, gowright.RetryOptions{
        MaxAttempts: 3,
        Delay:       1 * time.Second,
    })
}
```

### Retry с репортером

```go
// Retry хорошо работает вместе с AllureReporter —
// результат записывается только для финальной (успешной или нет) попытки.
func TestWithRetryAndAllure(t *testing.T) {
    gowright.RetryWithPage(t, suite, func(t testing.TB, page *gowright.Page) {
        allure.WrapTest(t, page, func() {
            page.Goto("https://example.com")
            gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
        })
    })
}
```

---

## 15. BrowserPool — параллельный запуск

```go
func TestParallelCrawl(t *testing.T) {
    // Создать пул из 4 браузеров
    pool, err := gowright.NewBrowserPool(4, gowright.LaunchOptions{
        Headless: true,
        Timeout:  30 * time.Second,
    })
    if err != nil {
        t.Fatal(err)
    }
    defer pool.Close()

    pages := []struct {
        name  string
        url   string
        title string
    }{
        {"home",    "https://example.com",         "Example Domain"},
        {"about",   "https://example.com/about",   "About"},
        {"contact", "https://example.com/contact", "Contact"},
        {"blog",    "https://example.com/blog",    "Blog"},
    }

    for _, tc := range pages {
        tc := tc // важно: захватить переменную
        t.Run(tc.name, func(t *testing.T) {
            t.Parallel() // запускать параллельно

            // AcquireWithTest: взять страницу из пула, вернуть в t.Cleanup
            page := pool.AcquireWithTest(t)

            if err := page.Goto(tc.url); err != nil {
                t.Fatal(err)
            }
            gowright.ExpectPage(t, page).ToHaveTitleContaining(tc.title)
        })
    }
}
```

### Ручное управление страницами пула

```go
// Явный Acquire / Release (если нужен точный контроль)
func TestManualPool(t *testing.T) {
    pool, _ := gowright.NewBrowserPool(2)
    defer pool.Close()

    // Получить страницу (блокирует, если все заняты)
    page, err := pool.Acquire(10 * time.Second)
    if err != nil {
        t.Fatal(err)
    }
    defer pool.Release(page) // вернуть в пул

    page.Goto("https://example.com")
    t.Logf("свободно слотов: %d / %d", pool.Available(), pool.Size())
}
```

---

## 16. Page Object Model

POM — паттерн, при котором каждая страница приложения описывается отдельным Go-типом.

### Базовая страница

```go
// e2e/pages/base.go — уже встроен в фреймворк как gowright.BasePage

// Ваш тип встраивает BasePage и добавляет методы для конкретной страницы.
type LoginPage struct {
    gowright.BasePage
}

func NewLoginPage(page *gowright.Page) *LoginPage {
    return &LoginPage{
        BasePage: gowright.NewBasePage(page, "https://example.com/login"),
    }
}

// Локаторы — методы возвращают *gowright.Locator
func (lp *LoginPage) EmailField() *gowright.Locator {
    return lp.Locator("#email")
}

func (lp *LoginPage) PasswordField() *gowright.Locator {
    return lp.Locator("#password")
}

func (lp *LoginPage) SubmitButton() *gowright.Locator {
    return lp.Locator(`button[type="submit"]`)
}

func (lp *LoginPage) ErrorMessage() *gowright.Locator {
    return lp.Locator(".error-message")
}

// Действия — методы инкапсулируют бизнес-логику
func (lp *LoginPage) Login(email, password string) (*DashboardPage, error) {
    if err := lp.EmailField().Fill(email); err != nil {
        return nil, err
    }
    if err := lp.PasswordField().Fill(password); err != nil {
        return nil, err
    }
    if err := lp.SubmitButton().Click(); err != nil {
        return nil, err
    }
    return NewDashboardPage(lp.Page()), nil
}

func (lp *LoginPage) LoginExpectingError(email, password string) error {
    lp.EmailField().Fill(email)
    lp.PasswordField().Fill(password)
    lp.SubmitButton().Click()
    return lp.Page().WaitForSelector(".error-message")
}
```

```go
// e2e/pages/dashboard.go
type DashboardPage struct {
    gowright.BasePage
}

func NewDashboardPage(page *gowright.Page) *DashboardPage {
    return &DashboardPage{
        BasePage: gowright.NewBasePage(page, "https://example.com/dashboard"),
    }
}

func (dp *DashboardPage) WelcomeMessage() *gowright.Locator {
    return dp.Locator(".welcome-banner h2")
}

func (dp *DashboardPage) UserMenu() *gowright.Locator {
    return dp.Locator(".user-menu")
}

func (dp *DashboardPage) Logout() error {
    if err := dp.UserMenu().Click(); err != nil {
        return err
    }
    return dp.Locator(".logout-btn").Click()
}
```

### Тесты с POM

```go
func TestLogin_Success(t *testing.T) {
    page := suite.NewPage(t)
    loginPage := NewLoginPage(page)

    if err := loginPage.Open(); err != nil {
        t.Fatal(err)
    }

    dashboard, err := loginPage.Login("user@example.com", "correct-password")
    if err != nil {
        t.Fatal(err)
    }

    gowright.ExpectPage(t, dashboard.Page()).ToHaveURLContaining("/dashboard")
    gowright.ExpectLocator(t, dashboard.WelcomeMessage()).ToContainText("Добро пожаловать")
}

func TestLogin_WrongPassword(t *testing.T) {
    page := suite.NewPage(t)
    loginPage := NewLoginPage(page)

    loginPage.Open()
    err := loginPage.LoginExpectingError("user@example.com", "wrong-password")
    if err != nil {
        t.Fatal("ожидалось сообщение об ошибке")
    }

    gowright.ExpectLocator(t, loginPage.ErrorMessage()).
        ToBeVisible().
        ToContainText("Неверный пароль")
}

func TestLogout(t *testing.T) {
    page := suite.NewPage(t) // BeforeEach уже залогинил пользователя

    dashboard := NewDashboardPage(page)
    if err := dashboard.Logout(); err != nil {
        t.Fatal(err)
    }

    gowright.ExpectPage(t, page).ToHaveURLContaining("/login")
}
```

---

## 17. Reporters — HTML и Allure

### HTML-репортер

```go
func TestMain(m *testing.M) {
    suite = gowright.NewSuite()

    // Подключить репортер
    reporter := gowright.NewHTMLReporter(
        "testdata/report.html",     // путь к файлу
        "MyApp E2E Test Suite",     // заголовок
    )
    suite.UseHTMLReporter(reporter)

    code := m.Run()
    suite.TearDown() // автоматически вызывает reporter.Generate()
    os.Exit(code)
}
```

Отчёт будет содержать:
- Сводку: количество прошедших / упавших / пропущенных тестов
- Таблицу с именем, статусом, длительностью и скриншотом каждого теста
- Скриншоты при клике увеличиваются во весь экран

### Allure-репортер

```go
func TestMain(m *testing.M) {
    suite = gowright.NewSuite()

    allure := gowright.NewAllureReporter("allure-results")

    // Глобальные метки для всех тестов
    allure.Labels = []gowright.AllureLabel{
        {Name: "suite",     Value: "E2E"},
        {Name: "framework", Value: "gowright"},
        {Name: "language",  Value: "Go"},
        {Name: "env",       Value: os.Getenv("TEST_ENV")},
    }
    suite.UseAllureReporter(allure)

    code := m.Run()
    suite.TearDown()
    os.Exit(code)
}
```

```bash
# Просмотр отчёта
allure serve allure-results

# Генерация статического HTML
allure generate allure-results --clean -o allure-report
```

### Ручная запись результата с WrapTest

```go
func TestWithAllure(t *testing.T) {
    page := suite.NewPage(t)

    allure.WrapTest(t, page, func() {
        page.Goto("https://example.com")
        gowright.ExpectPage(t, page).ToHaveTitle("Example Domain")
    })
    // При провале — автоматически прикрепит скриншот к Allure-результату
}
```

---

## 18. Driver — мультибраузерность

### Обнаружение установленных браузеров

```go
func TestDetectBrowsers(t *testing.T) {
    browsers := gowright.DetectBrowsers()

    if len(browsers) == 0 {
        t.Fatal("no browsers detected — install Chrome or Chromium")
    }

    for _, b := range browsers {
        t.Logf("найден %-12s → %s", b.Engine, b.Path)
    }
    // найден chromium     → /usr/bin/google-chrome
    // найден firefox      → /usr/bin/firefox
}
```

### Пропустить тест если браузер не установлен

```go
func TestChromeOnly(t *testing.T) {
    gowright.RequireBrowser(t, gowright.EngineChromium)
    // тест продолжается только если Chrome установлен

    page := gowright.NewPage(t)
    page.Goto("https://example.com")
}

func TestFirefoxOnly(t *testing.T) {
    gowright.RequireBrowser(t, gowright.EngineFirefox)
    // пропускается с сообщением "firefox not found on this system"

    page := gowright.NewPage(t)
    page.Goto("https://example.com")
}
```

### Запуск по имени движка

```go
// Сейчас поддерживается только Chromium.
// Firefox и WebKit — заглушки, ожидают контрибьюторов.
browser, err := gowright.LaunchWithEngine(gowright.EngineChromium)

browser, err = gowright.LaunchWithEngine(gowright.EngineFirefox)
// error: Firefox support is not yet implemented

// Кросс-браузерные тесты (готово к расширению)
engines := []gowright.BrowserEngine{gowright.EngineChromium}
for _, engine := range engines {
    engine := engine
    t.Run(string(engine), func(t *testing.T) {
        gowright.RequireBrowser(t, engine)
        browser, err := gowright.LaunchWithEngine(engine)
        if err != nil {
            t.Skip(err)
        }
        defer browser.Close()
        // ...
    })
}
```

---

## 19. Переменные окружения

| Переменная | По умолчанию | Описание |
|---|---|---|
| `GOWRIGHT_HEADLESS` | `true` | `false` — открыть браузер в видимом режиме |
| `GOWRIGHT_UPDATE_SNAPSHOTS` | — | `true` — перезаписать все baseline-скриншоты |

```bash
# Отладка — видеть браузер
GOWRIGHT_HEADLESS=false go test ./e2e/... -v -run TestLogin

# Обновить все снапшоты после намеренного изменения UI
GOWRIGHT_UPDATE_SNAPSHOTS=true go test ./e2e/... -v

# Комбинировать
GOWRIGHT_HEADLESS=false GOWRIGHT_UPDATE_SNAPSHOTS=true go test ./e2e/... -v
```

---

## 20. CI/CD — GitHub Actions

```yaml
# .github/workflows/e2e.yml
name: E2E Tests

on:
  push:
    branches: [main, develop]
  pull_request:

jobs:
  e2e:
    runs-on: ubuntu-latest
    timeout-minutes: 30

    steps:
      - uses: actions/checkout@v4

      - uses: actions/setup-go@v5
        with:
          go-version: "1.21"
          cache: true

      - name: Install Chrome
        run: |
          sudo apt-get update
          sudo apt-get install -y google-chrome-stable

      - name: Run E2E tests
        env:
          TEST_AUTH_TOKEN: ${{ secrets.TEST_AUTH_TOKEN }}
          GOWRIGHT_HEADLESS: "true"
        run: go test ./e2e/... -v -timeout 120s

      - name: Upload HTML report
        if: always()   # загружать даже при провале тестов
        uses: actions/upload-artifact@v4
        with:
          name: gowright-report
          path: e2e/testdata/report.html

      - name: Upload screenshots on failure
        if: failure()
        uses: actions/upload-artifact@v4
        with:
          name: failure-screenshots
          path: e2e/testdata/screenshots/

      - name: Upload Allure results
        if: always()
        uses: actions/upload-artifact@v4
        with:
          name: allure-results
          path: allure-results/
```

---

## 21. Полный пример проекта

Полный пример e2e-теста, использующего все возможности фреймворка:

```go
// e2e/checkout_test.go
package e2e_test

import (
    "testing"
    "time"

    "github.com/gowright/gowright"
    "myapp/e2e/pages"
)

// Проверить полный флоу: каталог → корзина → оформление заказа → успех.
func TestCheckoutFlow(t *testing.T) {
    gowright.RetryWithPage(t, suite, func(t testing.TB, page *gowright.Page) {

        // 1. Включить запись сетевого трафика
        netCap := page.CaptureNetwork()

        // 2. Начать видеозапись
        rec, err := page.StartRecording("testdata/recordings/checkout")
        if err != nil {
            t.Fatalf("start recording: %v", err)
        }

        // 3. Перейти в каталог через POM
        catalog := pages.NewCatalogPage(page)
        catalog.OpenAt("https://example.com")

        // 4. WaitForNetworkIdle — данные загружены
        page.WaitForNetworkIdle(500 * time.Millisecond)

        // 5. Добавить товар в корзину
        catalog.ProductCards().First().Click()
        page.Locator("#add-to-cart").Click()

        // 6. Дождаться ответа API корзины
        respCh := page.WaitForResponse("/api/cart")
        select {
        case entry := <-respCh:
            if entry.Response.Status != 200 {
                t.Fatalf("cart API: %d", entry.Response.Status)
            }
        case <-time.After(5 * time.Second):
            t.Fatal("cart API timeout")
        }

        // 7. Перейти в корзину
        done := page.WaitForNavigation()
        page.Locator(".cart-icon").Click()
        <-done

        // 8. Оформить заказ
        checkoutPage := pages.NewCheckoutPage(page)
        checkoutPage.FillShipping("Москва", "ул. Пушкина, 1", "101000")
        checkoutPage.SelectPaymentMethod("card")
        checkoutPage.FillCard("4242 4242 4242 4242", "12/26", "123")

        // 9. Снапшот формы перед отправкой
        gowright.SnapshotMatch(t, "checkout-filled-form", page,
            gowright.SnapshotOptions{Threshold: 0.3})

        // 10. Отправить заказ
        done = page.WaitForNavigation()
        checkoutPage.Submit()
        <-done

        // 11. Проверить успех
        gowright.ExpectPage(t, page).ToHaveURLContaining("/success")
        gowright.ExpectLocator(t, page.Locator("h1")).ToContainText("Заказ оформлен")

        // 12. Остановить видеозапись
        frames, _ := rec.Stop()
        t.Logf("видео: %d кадров → ffmpeg -r 10 -i frame_%%04d.png checkout.mp4", len(frames))

        // 13. Проверить, что не было ошибок в сетевых запросах
        for _, e := range netCap.FilterByURL("/api/") {
            if e.Response.Status >= 500 {
                t.Errorf("API 5xx: %s → %d", e.Request.URL, e.Response.Status)
            }
        }

        // 14. Сохранить HAR для анализа
        netCap.SaveHAR("testdata/checkout-trace.har")

    }, gowright.RetryOptions{MaxAttempts: 2, Delay: time.Second})
}
```

---

*gowright — браузерное тестирование, каким оно должно быть в Go-проекте: явное, типизированное, без магии.*