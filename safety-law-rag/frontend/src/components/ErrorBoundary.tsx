import { Component, type ReactNode } from 'react';

interface Props {
  children: ReactNode;
  resetKey?: string | number;
}

interface State {
  hasError: boolean;
}

export default class ErrorBoundary extends Component<Props, State> {
  state: State = { hasError: false };

  static getDerivedStateFromError(): State {
    return { hasError: true };
  }

  componentDidUpdate(prevProps: Props) {
    if (prevProps.resetKey !== this.props.resetKey && this.state.hasError) {
      this.setState({ hasError: false });
    }
  }

  render() {
    if (this.state.hasError) {
      return (
        <aside className="hidden w-[340px] shrink-0 border-l border-[var(--color-border)] bg-[var(--color-bg-soft)] p-5 lg:flex lg:h-screen lg:flex-col">
          <div className="rounded-2xl border border-red-200 bg-red-50 p-4 text-sm text-red-700">
            来源面板加载失败，请重新点击引用或重新提问。
          </div>
        </aside>
      );
    }

    return this.props.children;
  }
}
