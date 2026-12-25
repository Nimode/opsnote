import { Outlet } from "react-router-dom";
import { Layout } from "antd";

const ErrorLayout = ({ children }: { children?: React.ReactNode }) => {
  return (
    <Layout className="min-h-dvh overflow-y-auto px-4">
      <div className="relative my-auto">{children || <Outlet />}</div>
    </Layout>
  );
};

export default ErrorLayout;
