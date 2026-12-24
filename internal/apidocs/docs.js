'use strict';

const account = document.getElementById('account');
const login = document.getElementById('login');
const logout = document.getElementById('logout');

async function showAccount() {
  const res = await fetch('/api/v1/me');
  if (res.ok) {
    const me = await res.json();
    account.textContent = `Logged in as ${me.user.name}`;
  } else {
    account.textContent = 'Not logged in';
  }
  login.hidden = res.ok;
  logout.hidden = !res.ok;
}

logout.addEventListener('click', async () => {
  await fetch('/auth/logout', { method: 'POST' });
  await showAccount();
});

SwaggerUIBundle({
  url: 'openapi.json',
  dom_id: '#docs',
  deepLinking: true,
  validatorUrl: null, // do not send the spec to an external service
});
showAccount();
