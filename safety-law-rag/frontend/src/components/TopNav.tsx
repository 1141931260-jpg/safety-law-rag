import type { ReactNode } from 'react';

export type AppPage = 'chat' | 'audit' | 'knowledge';

interface Props {
  page: AppPage;
  onNavigate: (page: AppPage) => void;
  rightSlot?: ReactNode;
}

export default function TopNav({ page, onNavigate, rightSlot }: Props) {
  const tabs: { id: AppPage; label: string }[] = [
    { id: 'chat', label: '法规溯源问答' },
    { id: 'audit', label: 'SOP 合规体检' },
    { id: 'knowledge', label: '法规知识库' },
  ];

  return (
    <header className="flex h-16 shrink-0 items-center justify-between border-b border-[var(--color-border)] bg-white/95 px-6 shadow-[0_1px_3px_rgba(15,23,42,0.04)] backdrop-blur">
      <div className="flex items-center gap-3">
        <img
          src="/logo.png"
          alt="EHS 合规智审"
          className="h-9 w-9 rounded-xl object-cover shadow-[0_3px_10px_rgba(18,45,84,0.28)]"
        />
        <div className="flex items-center gap-2">
          <span className="text-lg font-bold tracking-tight text-[#0f2342]">EHS 合规智审</span>
          <span className="hidden rounded-md border border-blue-200/80 bg-blue-50 px-1.5 py-0.5 text-[10px] font-semibold text-blue-700 sm:inline-block">
            V2
          </span>
        </div>
      </div>

      <nav className="flex h-full items-center gap-2">
        {tabs.map((tab) => {
          const active = page === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              onClick={() => onNavigate(tab.id)}
              className={`relative flex h-full items-center px-3.5 text-sm font-semibold transition-colors duration-200 ${
                active ? 'text-[#0f2342]' : 'text-slate-500 hover:text-[#0f2342]'
              }`}
            >
              <span>{tab.label}</span>
              <span
                className={`absolute bottom-0 left-2 right-2 h-[3px] rounded-t-full bg-gradient-to-r from-[#122d54] to-[#1d4ed8] transition-all duration-200 ${
                  active ? 'scale-x-100 opacity-100' : 'scale-x-0 opacity-0'
                }`}
              />
            </button>
          );
        })}
      </nav>

      <div className="flex min-w-[160px] items-center justify-end gap-2.5">
        {rightSlot}
      </div>
    </header>
  );
}
