/**
 * After a failed Nanako login the server sends the browser to
 * `/?login_error=<code>` (openapi loginCallback, 0.7.0). Cancelling the login
 * comes back to `/` and says nothing. Shown by a lazy piece of 我的旅书, so
 * deliberately NOT part of `copy` (whatever `copy` holds is in the entry chunk).
 */
export const loginErrorCopy = {
  codes: {
    server_error: 'Nanako 那边出了点问题，没能登录。过一会儿再试。',
    temporarily_unavailable: '登录的人有点多，暂时没能登录。等一会儿再试。',
    authorization_failed: '没能登录：Nanako 没有确认这次登录。再试一次。',
  } as Record<string, string>,
  other: '没能登录，再试一次。',
}
