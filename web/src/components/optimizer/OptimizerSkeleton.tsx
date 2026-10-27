// Loading state of the optimizer, shaped like the real layout (no jumps).
import { Card, Skeleton } from '@/components/ui'

export function OptimizerSkeleton() {
  return (
    <div aria-busy="true" aria-label="Loading video">
      <div className="mb-5 space-y-3">
        <div className="flex items-center justify-between">
          <Skeleton className="h-4 w-64" />
          <div className="flex gap-1">
            <Skeleton className="size-7" />
            <Skeleton className="size-7" />
            <Skeleton className="size-7" />
          </div>
        </div>
        <Card className="flex flex-col gap-5 p-5 lg:flex-row lg:items-center">
          <Skeleton className="hidden aspect-video w-[184px] rounded-xl sm:block" />
          <div className="flex-1 space-y-2.5">
            <Skeleton className="h-5 w-40" />
            <Skeleton className="h-6 w-4/5" />
            <Skeleton className="h-4 w-3/5" />
            <div className="flex gap-2 pt-1.5">
              <Skeleton className="h-8 w-36" />
              <Skeleton className="h-8 w-44" />
            </div>
          </div>
          <Skeleton className="h-[130px] w-[270px] rounded-2xl" />
        </Card>
      </div>
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,62fr)_minmax(0,38fr)]">
        <div className="space-y-5">
          <Card className="p-2.5">
            <div className="grid grid-cols-5 gap-1.5">
              {Array.from({ length: 5 }).map((_, i) => (
                <Skeleton key={i} className="h-[74px] rounded-xl" />
              ))}
            </div>
            <div className="space-y-3 p-2.5 pt-5">
              <Skeleton className="h-5 w-56" />
              <Skeleton className="h-11" />
              <Skeleton className="h-2" />
              <Skeleton className="h-28" />
              <Skeleton className="h-40" />
            </div>
          </Card>
          <Skeleton className="h-72 rounded-[14px]" />
        </div>
        <Card className="space-y-4 p-4">
          <Skeleton className="h-8 w-40" />
          <div className="grid grid-cols-3 gap-1.5">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-9" />
            ))}
          </div>
          <Skeleton className="h-24" />
          <Skeleton className="h-9" />
          <Skeleton className="h-16" />
          <Skeleton className="h-11" />
          <Skeleton className="h-64" />
        </Card>
      </div>
    </div>
  )
}
