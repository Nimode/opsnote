import { Outlet } from "react-router-dom";
import { Layout } from "antd";

import DesktopTitlebar from "@/components/DesktopTitlebar";

const ErrorLayout = ({ children }: { children?: React.ReactNode }) => {
  return (
    <Layout className="h-dvh overflow-hidden bg-background text-foreground">
      <DesktopTitlebar />
      <div className="relative flex min-h-0 flex-1 overflow-y-auto px-4">
        <div className="my-auto w-full">{children || <Outlet />}</div>
      </div>
    </Layout>
  );
};

export default ErrorLayout;
