/** @OnlyCurrentDoc */

const BUDGETS = 'Бюджеты';
const TRANSACTIONS = 'Транзакции';
const REPORT = 'Отчёт';
const SIGN_IN = 'Войдите через меню CashApp';
const CHECK_TX = 'Проверьте запись в API перед повтором';

function onOpen() {
  SpreadsheetApp.getUi().createMenu('CashApp')
    .addItem('Войти', 'showLogin')
    .addItem('Обновить отчёт', 'refreshReport')
    .addItem('Выйти', 'logout')
    .addToUi();
}

function showLogin() {
  ScriptApp.requireAllScopes(ScriptApp.AuthMode.FULL);
  const page = HtmlService.createTemplateFromFile('Login');
  page.gateway = PropertiesService.getUserProperties().getProperty('gateway') || '';
  SpreadsheetApp.getUi().showModalDialog(
    page.evaluate().setWidth(410).setHeight(360), 'Вход в CashApp');
}

// Устанавливаемый триггер запускается с правами создателя. Нужна личная таблица.
function checkOwner_(book) {
  const owner = book.getOwner();
  const me = Session.getEffectiveUser().getEmail();
  if (!owner || !me || owner.getEmail() !== me ||
      book.getEditors().concat(book.getViewers()).some(user => user.getEmail() !== me)) {
    throw new Error('Используйте личную копию без общего доступа.');
  }
}

function login(url, email, password) {
  const book = SpreadsheetApp.getActiveSpreadsheet();
  checkOwner_(book);
  const gateway = url.trim().replace(/\/+$/, '');
  if (!/^https:\/\/[a-z0-9.-]+\.[a-z]{2,}(?::\d{1,5})?$/i.test(gateway)) {
    throw new Error('Укажите HTTPS-адрес Gateway без /api.');
  }
  const props = PropertiesService.getUserProperties();
  const account = email.trim().toLowerCase();
  if (props.getProperty('account') && props.getProperty('account') !== account) {
    throw new Error('Для другого аккаунта используйте чистую копию шаблона.');
  }
  const data = request_(gateway, '/api/auth/login', '', {email: account, password}, 200);
  if (!data || !data.access_token) throw new Error('Gateway не вернул токен.');
  prepare_(book);
  props.setProperties({gateway, account, token: data.access_token});
  book.toast('Можно отправлять строки и получать отчёт.', 'CashApp');
}

function prepare_(book) {
  const budgets = book.getSheetByName(BUDGETS);
  const transactions = book.getSheetByName(TRANSACTIONS);
  const report = book.getSheetByName(REPORT);
  if (!budgets || !transactions || !report ||
      budgets.getRange('D6').getValue() !== 'Отправить' ||
      transactions.getRange('F6').getValue() !== 'Отправить' ||
      report.getRange('D5').getValue() !== 'Обновить') {
    throw new Error('Откройте шаблон CashApp и проверьте заголовки.');
  }
  const checkbox = SpreadsheetApp.newDataValidation().requireCheckbox().setAllowInvalid(false).build();
  budgets.getRange('D7:D').setDataValidation(checkbox);
  transactions.getRange('F7:F').setDataValidation(checkbox);
  report.getRange('D6').setDataValidation(checkbox);
  const status = report.getRange('E6');
  if (String(status.getValue()).endsWith(SIGN_IN)) {
    status.setValue('Выберите даты и отметьте «Обновить»');
  }
  budgets.setFrozenRows(6);
  transactions.setFrozenRows(6);
  if (!ScriptApp.getProjectTriggers().some(t => t.getHandlerFunction() === 'cashAppEdit')) {
    ScriptApp.newTrigger('cashAppEdit').forSpreadsheet(book).onEdit().create();
  }
}

function logout() {
  PropertiesService.getUserProperties().deleteProperty('token');
  ScriptApp.getProjectTriggers().filter(t => t.getHandlerFunction() === 'cashAppEdit')
    .forEach(t => ScriptApp.deleteTrigger(t));
  SpreadsheetApp.getActiveSpreadsheet().toast('Сеанс завершён. Данные на листах сохранены.', 'CashApp');
}

function rejected_(message) {
  const err = new Error(message);
  err.rejected = true;
  return err;
}

function request_(gateway, path, token, body, expected) {
  const options = {method: body ? 'post' : 'get', muteHttpExceptions: true, followRedirects: false};
  if (token) options.headers = {Authorization: 'Bearer ' + token};
  if (body) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(body);
  }
  let response;
  try {
    response = UrlFetchApp.fetch(gateway + path, options);
  } catch (_) {
    throw new Error('Нет ответа от Gateway');
  }
  const code = response.getResponseCode();
  if (code === 401) {
    if (!token) throw new Error('Неверный email или пароль.');
    PropertiesService.getUserProperties().deleteProperty('token');
    throw rejected_(SIGN_IN);
  }
  if (code === 409) throw rejected_('Нет бюджета или превышен лимит');
  if (code === 400) throw rejected_('Проверьте введённые данные');
  if (code !== expected) throw new Error('Gateway вернул HTTP ' + code);
  try {
    return JSON.parse(response.getContentText());
  } catch (_) {
    throw new Error('Некорректный ответ Gateway');
  }
}

function api_(path, body) {
  const {gateway, token} = PropertiesService.getUserProperties().getProperties();
  if (!gateway || !token) throw rejected_(SIGN_IN);
  return request_(gateway, path, token, body, body ? 201 : 200);
}

// Приводим календарный день к формату Ledger в часовом поясе таблицы.
function day_(value, book) {
  if (value instanceof Date && Number.isFinite(value.getTime())) {
    return Utilities.formatDate(value, book.getSpreadsheetTimeZone(), 'yyyy-MM-dd');
  }
  const text = String(value).trim();
  const date = new Date(text + 'T00:00:00Z');
  if (!/^\d{4}-\d{2}-\d{2}$/.test(text) || !Number.isFinite(date.getTime()) ||
      date.toISOString().slice(0, 10) !== text) throw new Error('Укажите дату ГГГГ-ММ-ДД');
  return text;
}

function positive_(value) {
  if (!Number.isFinite(value) || value <= 0 || Math.abs(value * 100 - Math.round(value * 100)) > 0.00001) {
    throw new Error('Нужно число больше нуля, до двух знаков после запятой');
  }
  return value;
}

function cashAppEdit(e) {
  const cell = e.range;
  const sheet = cell.getSheet();
  const name = sheet.getName();
  const row = cell.getRow();
  if (cell.getNumRows() !== 1 || cell.getNumColumns() !== 1 || e.value !== 'TRUE') return;
  if (name === REPORT && cell.getA1Notation() === 'D6') {
    loadReport_(e.source);
    return;
  }
  if (row < 7 || !((name === BUDGETS && cell.getColumn() === 4) ||
                   (name === TRANSACTIONS && cell.getColumn() === 6))) return;

  const tx = name === TRANSACTIONS;
  const status = sheet.getRange(row, tx ? 8 : 5);
  const lock = LockService.getDocumentLock();
  lock.waitLock(30000);
  try {
    if (cell.getValue() !== true) return;
    // При повторном событии или неизвестном результате POST не дублируем расход.
    if (tx && (sheet.getRange(row, 7).getValue() !== '' || status.getValue() === CHECK_TX)) return;
    checkOwner_(e.source);
    const values = sheet.getRange(row, 2, 1, tx ? 4 : 2).getValues()[0];
    const category = String(values[tx ? 1 : 0]).trim();
    if (!category) throw new Error('Укажите категорию');
    if (!tx) {
      api_('/api/budgets', {category, limit: positive_(values[1])});
      status.setValue('Сохранено');
      return;
    }

    const payload = {date: day_(values[0], e.source), category,
      amount: positive_(values[2]), description: String(values[3])};
    status.setValue(CHECK_TX);
    SpreadsheetApp.flush();
    const result = api_('/api/transactions', payload);
    if (!result || !Number.isInteger(result.id) || result.id < 1) return;
    sheet.getRange(row, 7, 1, 2).setValues([[result.id, 'Сохранено']]);
  } catch (err) {
    if (!tx || status.getValue() !== CHECK_TX || err.rejected) {
      status.setValue(err.message);
    }
  } finally {
    cell.setValue(false);
    SpreadsheetApp.flush();
    lock.releaseLock();
  }
}

function refreshReport() {
  loadReport_(SpreadsheetApp.getActiveSpreadsheet());
}

function loadReport_(book) {
  const sheet = book.getSheetByName(REPORT);
  const status = sheet.getRange('E6');
  const lock = LockService.getDocumentLock();
  lock.waitLock(30000);
  try {
    checkOwner_(book);
    const [from, to] = sheet.getRange('B6:C6').getValues()[0].map(v => day_(v, book));
    if (from > to) throw new Error('Начало периода позже конца');
    const totals = api_('/api/reports/summary?from=' + from + '&to=' + to);
    if (!totals || Array.isArray(totals) || typeof totals !== 'object' ||
        !Object.values(totals).every(Number.isFinite)) throw new Error('Некорректный отчёт');
    const rows = Object.entries(totals).sort((a, b) => b[1] - a[1])
      .map(([category, amount]) => [category.startsWith('=') ? "'" + category : category, amount]);
    const previous = Math.max(0, sheet.getLastRow() - 8);
    if (8 + rows.length > sheet.getMaxRows()) {
      sheet.insertRowsAfter(sheet.getMaxRows(), 8 + rows.length - sheet.getMaxRows());
    }
    if (rows.length) {
      sheet.getRange(9, 2, rows.length, 2).setValues(rows);
      sheet.getRange(9, 3, rows.length, 1).setNumberFormat('#,##0.00');
    }
    if (previous > rows.length) sheet.getRange(9 + rows.length, 2, previous - rows.length, 2).clearContent();
    status.setValue(rows.length ? 'Загружено за ' + from + ' — ' + to : 'Нет расходов за период');
  } catch (err) {
    status.setValue('Отчёт не обновлён. ' + err.message);
  } finally {
    sheet.getRange('D6').setValue(false);
    SpreadsheetApp.flush();
    lock.releaseLock();
  }
}
