/** The EasyPay mark. Its own module so pages outside the app (Login) do not load the sidebar. */
export function Logo({ collapsed }: { collapsed?: boolean }) {
  return (
    <div className="flex items-center gap-2 font-semibold tracking-tight">
      <span className="flex size-7 shrink-0 items-center justify-center rounded-md bg-primary text-sm font-bold text-primary-foreground">E</span>
      {!collapsed && <span className="text-base">EasyPay</span>}
    </div>
  );
}
