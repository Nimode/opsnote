import { useState } from "react";
import { useDebounceFn, useRequest } from "ahooks";
import { Select, type SelectProps } from "antd";

import type { ServerOption } from "@/domain/asset";
import { listServerOptions } from "@/repository/asset";

interface Props extends Omit<SelectProps<string>, "options" | "onSearch"> {
  initialServer?: ServerOption;
}

const ServerSelect = ({ initialServer, onChange, ...props }: Props) => {
  const [keyword, setKeyword] = useState("");
  const [selected, setSelected] = useState<{ value: string; label: string }>();
  const { data, loading } = useRequest(() => listServerOptions(keyword), { refreshDeps: [keyword] });
  const { run: search } = useDebounceFn(setKeyword, { wait: 250 });
  const options = (data?.items ?? []).map((server) => ({ value: server.id, label: `${server.name}（${server.host}）` }));
  const current = selected ?? (initialServer ? { value: initialServer.id, label: `${initialServer.name}（${initialServer.host}）` } : undefined);
  if (current && !options.some((option) => option.value === current.value)) options.unshift(current);

  return (
    <Select<string>
      {...props}
      allowClear
      showSearch={{ filterOption: false, onSearch: search }}
      loading={loading}
      options={options}
      onChange={(value, option) => {
        const picked = Array.isArray(option) ? option[0] : option;
        setSelected(picked ? { value, label: String(picked.label) } : undefined);
        onChange?.(value, option);
      }}
    />
  );
};

export default ServerSelect;
