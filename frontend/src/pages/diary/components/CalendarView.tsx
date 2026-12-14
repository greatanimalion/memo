import React, { useMemo, useState } from "react";
import dayjs, { Dayjs } from "dayjs";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { Select } from "antd";

import type { FormInstance } from "antd";

interface CalendarViewProps {
  getDateData: (dateKey: string) => {
    todos: Array<{ text: string; completed: boolean }>;
    note?: string;
  };
  handleDateSelect: (value: Dayjs) => void;
  handleMonthChange: (value: Dayjs) => void;
  setIsModalOpen: (open: boolean) => void;
  form: FormInstance;
}

const WEEKDAY_LABELS = ["日", "一", "二", "三", "四", "五", "六"];

const CalendarView: React.FC<CalendarViewProps> = ({
  getDateData,
  handleDateSelect,
  handleMonthChange,
  setIsModalOpen,
  form,
}) => {
  const [viewDate, setViewDate] = useState<Dayjs>(() =>
    dayjs().startOf("month"),
  );
  const [selectedDate, setSelectedDate] = useState<Dayjs>(() => dayjs());

  const yearOptions = useMemo(() => {
    const currentYear = viewDate.year();
    return Array.from({ length: 21 }, (_, i) => {
      const year = currentYear - 10 + i;
      return { label: `${year}年`, value: year };
    });
  }, [viewDate]);

  const monthOptions = useMemo(
    () =>
      Array.from({ length: 12 }, (_, i) => ({
        label: `${i + 1}月`,
        value: i,
      })),
    [],
  );

  const gridDays = useMemo(() => {
    const firstDay = viewDate.startOf("month");
    const gridStart = firstDay.subtract(firstDay.day(), "day");
    return Array.from({ length: 42 }, (_, i) => gridStart.add(i, "day"));
  }, [viewDate]);

  const changeMonth = (date: Dayjs) => {
    const next = date.startOf("month");
    setViewDate(next);
    handleMonthChange(next);
  };

  const handleSelect = (date: Dayjs) => {
    setSelectedDate(date);
    if (!date.isSame(viewDate, "month")) {
      changeMonth(date);
    }
    handleDateSelect(date);
    const data = getDateData(date.format("YYYY-MM-DD"));
    form.setFieldsValue({
      todos: data.todos.map((todo) => ({
        text: todo.text,
        completed: todo.completed,
      })),
      note: data.note ?? "",
    });
    setIsModalOpen(true);
  };

  const handleToday = () => {
    const today = dayjs();
    setSelectedDate(today);
    changeMonth(today);
  };

  const today = dayjs();

  return (
    <div
      className="rounded-2xl p-6 shadow-lg"
      style={{ backgroundColor: "var(--bg-primary)" }}
    >
      <div className="mb-5">
        <h2
          className="flex items-center gap-2 text-xl font-bold"
          style={{ color: "var(--text-primary)" }}
        >
          <CalendarDays size={20} style={{ color: "var(--accent-color)" }} />
          日历视图
        </h2>
        <p
          className="mt-1 text-sm"
          style={{ color: "var(--text-tertiary)" }}
        >
          点击日期查看或编辑待办事项
        </p>
      </div>

      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <Select
            value={viewDate.year()}
            options={yearOptions}
            onChange={(year) => changeMonth(viewDate.year(year))}
            style={{ width: 104 }}
            size="middle"
          />
          <Select
            value={viewDate.month()}
            options={monthOptions}
            onChange={(month) => changeMonth(viewDate.month(month))}
            style={{ width: 88 }}
            size="middle"
          />
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={handleToday}
            className="cursor-pointer rounded-lg px-3 py-1.5 text-sm font-medium transition-colors"
            style={{
              color: "var(--accent-color)",
              backgroundColor:
                "color-mix(in srgb, var(--accent-color) 10%, transparent)",
            }}
          >
            今天
          </button>
          <div
            className="flex items-center gap-1 rounded-lg p-1"
            style={{ backgroundColor: "var(--bg-tertiary)" }}
          >
            <button
              type="button"
              aria-label="上个月"
              onClick={() => changeMonth(viewDate.subtract(1, "month"))}
              className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-hover"
              style={{ color: "var(--text-secondary)" }}
            >
              <ChevronLeft size={16} />
            </button>
            <button
              type="button"
              aria-label="下个月"
              onClick={() => changeMonth(viewDate.add(1, "month"))}
              className="flex h-7 w-7 cursor-pointer items-center justify-center rounded-md transition-colors hover:bg-hover"
              style={{ color: "var(--text-secondary)" }}
            >
              <ChevronRight size={16} />
            </button>
          </div>
        </div>
      </div>

      <div
        className="rounded-xl  p-2 sm:p-3"
        style={{
          borderColor: "var(--border-color)",
          backgroundColor: "var(--bg-secondary)",
        }}
      >
        <div className="mb-1 grid grid-cols-7">
          {WEEKDAY_LABELS.map((label, index) => (
            <div
              key={label}
              className="py-2 text-center text-xs font-semibold"
              style={{
                color:
                  index === 0 || index === 6
                    ? "color-mix(in srgb, var(--accent-color) 75%, var(--text-tertiary))"
                    : "var(--text-tertiary)",
              }}
            >
              {label}
            </div>
          ))}
        </div>

        <div className="grid grid-cols-7 gap-1 sm:gap-1.5">
          {gridDays.map((date) => {
            const dateKey = date.format("YYYY-MM-DD");
            const inMonth = date.month() === viewDate.month();
            const isToday = date.isSame(today, "day");
            const isSelected = date.isSame(selectedDate, "day");
            const data = getDateData(dateKey);
            const incompleteCount = data.todos.filter(
              (todo) => !todo.completed,
            ).length;
            const completedCount = data.todos.length - incompleteCount;

            return (
              <button
                key={dateKey}
                type="button"
                onClick={() => handleSelect(date)}
                className="relative flex h-17 cursor-pointer flex-col items-center justify-center rounded-xl border p-1.5 
                text-center transition-all sm:h-19.5 sm:p-2"
                style={{
                  borderColor: isSelected
                    ? "var(--accent-color)"
                    : "transparent",
                  backgroundColor: isSelected
                    ? "color-mix(in srgb, var(--accent-color) 12%, var(--bg-primary))"
                    : "var(--bg-primary)",
                  opacity: inMonth ? 1 : 0.4,
                  boxShadow: isSelected ? "var(--shadow-sm)" : "none",
                }}
                onMouseEnter={(e) => {
                  if (!isSelected) {
                    e.currentTarget.style.backgroundColor = "var(--bg-hover)";
                  }
                }}
                onMouseLeave={(e) => {
                  if (!isSelected) {
                    e.currentTarget.style.backgroundColor = "var(--bg-primary)";
                  }
                }}
              >
                <span
                  className="flex h-6 w-6 items-center justify-center rounded-full text-[13px] font-medium sm:h-7 sm:w-7 sm:text-sm"
                  style={{
                    color: isSelected
                      ? "#ffffff"
                      : isToday
                        ? "var(--accent-color)"
                        : "var(--text-primary)",
                    backgroundColor: isSelected
                      ? "var(--accent-color)"
                      : isToday
                        ? "color-mix(in srgb, var(--accent-color) 12%, transparent)"
                        : "transparent",
                    fontWeight: isToday || isSelected ? 600 : 500,
                  }}
                >
                  {date.date()}
                </span>

                {data.note && (
                  <span
                    className="absolute right-1.5 top-1.5 rounded-full px-1.5 py-0.5 text-[10px] font-semibold leading-none"
                    style={{
                      color: "var(--info-color)",
                      backgroundColor:
                        "color-mix(in srgb, var(--info-color) 15%, transparent)",
                    }}
                  >
                    笔记
                  </span>
                )}

                {data.todos.length > 0 && (
                  <div className="absolute inset-x-0 bottom-1.5 flex items-center justify-center gap-1">
                    {incompleteCount > 0 && (
                      <span
                        className="rounded-full px-1.5 py-0.5 text-[10px] font-bold leading-none text-white"
                        style={{ backgroundColor: "var(--error-color)" }}
                      >
                        {incompleteCount}
                      </span>
                    )}
                    {completedCount > 0 && (
                      <span
                        className="rounded-full px-1.5 py-0.5 text-[10px] font-bold leading-none text-white"
                        style={{ backgroundColor: "var(--success-color)" }}
                      >
                        {completedCount}
                      </span>
                    )}
                  </div>
                )}
              </button>
            );
          })}
        </div>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <span
          className="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
          style={{
            color: "var(--error-color)",
            backgroundColor:
              "color-mix(in srgb, var(--error-color) 12%, transparent)",
          }}
        >
          <span
            className="h-2 w-2 rounded-full"
            style={{ backgroundColor: "var(--error-color)" }}
          />
          未完成
        </span>
        <span
          className="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
          style={{
            color: "var(--success-color)",
            backgroundColor:
              "color-mix(in srgb, var(--success-color) 12%, transparent)",
          }}
        >
          <span
            className="h-2 w-2 rounded-full"
            style={{ backgroundColor: "var(--success-color)" }}
          />
          已完成
        </span>
        <span
          className="flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold"
          style={{
            color: "var(--info-color)",
            backgroundColor:
              "color-mix(in srgb, var(--info-color) 12%, transparent)",
          }}
        >
          <span
            className="h-2 w-2 rounded-full"
            style={{ backgroundColor: "var(--info-color)" }}
          />
          有笔记
        </span>
      </div>
    </div>
  );
};

export default CalendarView;
