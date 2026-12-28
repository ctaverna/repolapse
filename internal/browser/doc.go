// Package browser drives a browser of the machine (Google Chrome, Chromium or Microsoft Edge) that shows no
// window, with the little of the DevTools protocol that repolapse needs: start it, open a page of ours,
// evaluate an expression in it and read the value back, end it.
//
// The program and the browser talk through two pipes that only the two have: no network port is opened.
// The browser runs with a profile of its own, in a private folder that is removed at the end, so it does
// not read or change the profile of the user and works while the browser of the user is open. Nothing is
// downloaded: the browser is one that is already installed.
package browser
