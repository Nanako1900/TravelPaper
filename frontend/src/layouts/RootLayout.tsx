import { Outlet, ScrollRestoration } from 'react-router'

/** Phone-first column: full width on phones, 480px centred on larger screens (ui.md §2). */
export function RootLayout() {
  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-content flex-col bg-ground">
      <Outlet />
      <ScrollRestoration />
    </div>
  )
}
